import { execFileSync } from 'node:child_process';

export async function githubRequest(token, path, options = {}) {
  const url = path.startsWith('https://') ? path : `https://api.github.com${path}`;
  const res = await fetch(url, {
    ...options,
    headers: {
      Accept: 'application/vnd.github+json',
      Authorization: `Bearer ${token}`,
      'X-GitHub-Api-Version': '2022-11-28',
      ...(options.body ? { 'Content-Type': 'application/json' } : {}),
      ...(options.headers || {}),
    },
  });
  if (!res.ok) {
    const body = await res.text();
    const err = new Error(`GitHub API ${options.method || 'GET'} ${path} failed (${res.status}): ${body}`);
    err.status = res.status;
    throw err;
  }
  if (res.status === 204) {
    return null;
  }
  return res.json();
}

export async function fetchAllRestPages(token, basePath, extractItems = (data) => data) {
  const items = [];
  let page = 1;
  while (page <= 40) {
    const sep = basePath.includes('?') ? '&' : '?';
    const data = await githubRequest(token, `${basePath}${sep}per_page=100&page=${page}`);
    const pageItems = extractItems(data);
    if (!Array.isArray(pageItems) || pageItems.length === 0) {
      break;
    }
    items.push(...pageItems);
    if (pageItems.length < 100) {
      break;
    }
    page += 1;
  }
  return { items, truncated: page > 40 };
}

export async function fetchCombinedStatuses(token, owner, repo, headSha) {
  const res = await fetchAllRestPages(
    token,
    `/repos/${owner}/${repo}/commits/${headSha}/status`,
    (d) => d.statuses || [],
  );
  return res.items;
}

export async function fetchAllReviewThreads(token, owner, repo, prNumber) {
  const threads = [];
  let cursor = null;
  let pages = 0;
  while (pages < 50) {
    const query = `
      query($owner: String!, $repo: String!, $number: Int!, $cursor: String) {
        repository(owner: $owner, name: $repo) {
          pullRequest(number: $number) {
            reviewThreads(first: 100, after: $cursor) {
              pageInfo { hasNextPage endCursor }
              nodes {
                id
                path
                isResolved
                isOutdated
                resolvedBy { login }
                comments(first: 20) {
                  nodes {
                    body
                    author { login }
                  }
                }
              }
            }
          }
        }
      }
    `;
    const payload = await githubRequest(token, '/graphql', {
      method: 'POST',
      body: JSON.stringify({ query, variables: { owner, repo, number: prNumber, cursor } }),
    });
    if (payload.errors?.length) {
      throw new Error(`GraphQL reviewThreads error: ${JSON.stringify(payload.errors)}`);
    }
    const conn = payload.data?.repository?.pullRequest?.reviewThreads;
    if (!conn) {
      return { threads, truncated: true };
    }
    threads.push(...conn.nodes);
    pages += 1;
    if (!conn.pageInfo.hasNextPage) {
      return { threads, truncated: false };
    }
    cursor = conn.pageInfo.endCursor;
  }
  return { threads, truncated: true };
}

async function downloadCiGateMetaForRun(token, owner, repo, runId) {
  const artifactsData = await githubRequest(
    token,
    `/repos/${owner}/${repo}/actions/runs/${runId}/artifacts?name=ci-gate-meta`,
  );
  const artifact = (artifactsData?.artifacts || []).find((a) => !a.expired && a.name === 'ci-gate-meta');
  if (!artifact) {
    return null;
  }
  const zipRes = await fetch(artifact.archive_download_url, {
    headers: {
      Authorization: `Bearer ${token}`,
      Accept: 'application/vnd.github+json',
      'X-GitHub-Api-Version': '2022-11-28',
    },
  });
  if (!zipRes.ok) {
    process.stderr.write(`Failed to download ci-gate-meta artifact for run ${runId}: HTTP ${zipRes.status}\n`);
    return null;
  }
  const zipBuffer = Buffer.from(await zipRes.arrayBuffer());
  const extracted = execFileSync(
    'python3',
    [
      '-c',
      'import io,sys,zipfile; z=zipfile.ZipFile(io.BytesIO(sys.stdin.buffer.read())); sys.stdout.write(z.read("ci-gate-meta.json").decode("utf-8"))',
    ],
    { input: zipBuffer, encoding: 'utf8' },
  );
  return JSON.parse(extracted);
}

export async function fetchCiGateArtifactMeta(token, owner, repo, headSha, expectedRunId = null) {
  try {
    if (expectedRunId) {
      return await downloadCiGateMetaForRun(token, owner, repo, expectedRunId);
    }
    const runsData = await githubRequest(
      token,
      `/repos/${owner}/${repo}/actions/workflows/ci.yml/runs?head_sha=${encodeURIComponent(headSha)}&status=completed&per_page=10`,
    );
    const matchingRun = (runsData?.workflow_runs || []).find(
      (r) => r.head_sha === headSha && r.conclusion === 'success',
    );
    if (!matchingRun) {
      return null;
    }
    return await downloadCiGateMetaForRun(token, owner, repo, matchingRun.id);
  } catch (err) {
    process.stderr.write(`fetchCiGateArtifactMeta(${headSha}) failed: ${err instanceof Error ? err.message : String(err)}\n`);
    return null;
  }
}

export async function fetchLatestMainCiGateMeta(token, owner, repo, defaultBranch, currentMainHeadSha) {
  const exact = await fetchCiGateArtifactMeta(token, owner, repo, currentMainHeadSha);
  if (exact) {
    return exact;
  }
  try {
    const runsData = await githubRequest(
      token,
      `/repos/${owner}/${repo}/actions/workflows/ci.yml/runs?branch=${encodeURIComponent(defaultBranch)}&event=push&status=completed&per_page=5`,
    );
    const latestSuccess = (runsData?.workflow_runs || []).find((r) => r.conclusion === 'success');
    if (!latestSuccess) {
      return null;
    }
    return await downloadCiGateMetaForRun(token, owner, repo, latestSuccess.id);
  } catch (err) {
    process.stderr.write(`fetchLatestMainCiGateMeta failed: ${err instanceof Error ? err.message : String(err)}\n`);
    return null;
  }
}

export async function fetchPackageScriptsAtRef(token, owner, repo, filePath, ref) {
  try {
    const data = await githubRequest(
      token,
      `/repos/${owner}/${repo}/contents/${encodeURIComponent(filePath).replace(/%2F/g, '/')}?ref=${encodeURIComponent(ref)}`,
    );
    if (!data?.content) {
      return null;
    }
    const decoded = Buffer.from(data.content, 'base64').toString('utf8');
    const parsed = JSON.parse(decoded);
    return parsed?.scripts || {};
  } catch (err) {
    process.stderr.write(`fetchPackageScriptsAtRef(${filePath}@${ref}) failed: ${err instanceof Error ? err.message : String(err)}\n`);
    return null;
  }
}

export async function fetchNightlyLatestConclusion(token, owner, repo, defaultBranch) {
  try {
    const data = await githubRequest(
      token,
      `/repos/${owner}/${repo}/actions/workflows/nightly.yml/runs?branch=${encodeURIComponent(defaultBranch)}&status=completed&per_page=1`,
    );
    const run = data?.workflow_runs?.[0];
    return run ? run.conclusion : null;
  } catch (err) {
    if (err?.status === 404) {
      return null;
    }
    process.stderr.write(`fetchNightlyLatestConclusion failed: ${err instanceof Error ? err.message : String(err)}\n`);
    return 'error';
  }
}

export async function ensureLabelExists(token, owner, repo, name, color, description) {
  try {
    await githubRequest(token, `/repos/${owner}/${repo}/labels`, {
      method: 'POST',
      body: JSON.stringify({ name, color, description }),
    });
  } catch (err) {
    if (err?.status !== 422) {
      throw err;
    }
  }
}
