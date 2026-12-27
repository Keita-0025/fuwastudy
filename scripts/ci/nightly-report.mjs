import { pathToFileURL } from 'node:url';

export const AUTOFIX_ELIGIBLE_KINDS = new Set([
  'go-ci',
  'web-ci',
  'db-atlas',
  'content-integrity',
  'ci-scripts',
]);

export function buildNightlyIssuePayload({ kind, title, summary, runUrl }) {
  const marker = `<!-- nightly-key: ${kind} -->`;
  const autofixEligible = AUTOFIX_ELIGIBLE_KINDS.has(kind);
  const labels = autofixEligible ? ['nightly-failure', 'nightly-autofix'] : ['nightly-failure', 'needs-human'];
  const metaLine = autofixEligible
    ? `<!-- nightly-autofix-meta: ${JSON.stringify({ kind, max_attempts: 2, attempts: 0 })} -->`
    : '<!-- nightly-human-only: true -->';

  const body = [
    marker,
    metaLine,
    `## Nightly 検証異常: ${title}`,
    '',
    `- 種別: \`${kind}\``,
    `- 自動修正対象: ${autofixEligible ? 'はい（`nightly-autofix`・最大2回まで）' : 'いいえ（人間判断必須）'}`,
    `- 実行ログ: ${runUrl}`,
    '',
    '### 概要',
    summary,
  ].join('\n');

  return {
    marker,
    title: `[Nightly] ${title}`,
    body,
    labels,
    autofixEligible,
  };
}

async function githubRequest(token, path, options = {}) {
  const res = await fetch(`https://api.github.com${path}`, {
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
    const text = await res.text();
    const err = new Error(`GitHub API ${path} failed (${res.status}): ${text}`);
    err.status = res.status;
    throw err;
  }
  return res.status === 204 ? null : res.json();
}

async function ensureLabel(token, owner, repo, name, color, description) {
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

async function upsertNightlyIssue(token, owner, repo, payload) {
  for (const label of payload.labels) {
    const color = label === 'nightly-autofix' ? '0e8a16' : 'b60205';
    await ensureLabel(token, owner, repo, label, color, `Nightly CI label: ${label}`);
  }

  const openIssues = await githubRequest(
    token,
    `/repos/${owner}/${repo}/issues?state=open&labels=nightly-failure&per_page=100`,
  );
  const existing = openIssues.find(
    (issue) => !issue.pull_request && typeof issue.body === 'string' && issue.body.includes(payload.marker),
  );

  if (existing) {
    await githubRequest(token, `/repos/${owner}/${repo}/issues/${existing.number}/comments`, {
      method: 'POST',
      body: JSON.stringify({
        body: `Nightly 再検知:\n\n${payload.body}`,
      }),
    });
    process.stdout.write(`Updated existing Nightly issue #${existing.number} for ${payload.marker}\n`);
    return;
  }

  const created = await githubRequest(token, `/repos/${owner}/${repo}/issues`, {
    method: 'POST',
    body: JSON.stringify({
      title: payload.title,
      body: payload.body,
      labels: payload.labels,
    }),
  });
  process.stdout.write(`Created Nightly issue #${created.number} for ${payload.marker}\n`);
}

async function runCli() {
  const token = process.env.GITHUB_TOKEN;
  const repository = process.env.GITHUB_REPOSITORY;
  const runUrl = process.env.NIGHTLY_RUN_URL || '';
  const resultsRaw = process.env.NIGHTLY_RESULTS_JSON || '{}';

  if (!token || !repository) {
    throw new Error('GITHUB_TOKEN and GITHUB_REPOSITORY are required');
  }

  const [owner, repo] = repository.split('/');
  const results = JSON.parse(resultsRaw);

  const checks = [
    { kind: 'go-ci', title: 'Go テスト・Lint・境界検証が失敗' },
    { kind: 'web-ci', title: 'Web テスト・Lint・型・ビルド検証が失敗' },
    { kind: 'db-atlas', title: 'DB / Atlas マイグレーション検証が失敗' },
    { kind: 'content-integrity', title: '教材マスター整合性チェックが失敗' },
    { kind: 'ci-scripts', title: 'CI ゲートテストが失敗' },
    { kind: 'vuln-audit', title: '依存パッケージの脆弱性を検出（人間判断必須）' },
    { kind: 'file-bloat', title: 'ソースコードの肥大化を検出（人間判断必須）' },
  ];

  for (const check of checks) {
    const status = results[check.kind];
    if (status && status !== 'success' && status !== 'skipped') {
      const payload = buildNightlyIssuePayload({
        kind: check.kind,
        title: check.title,
        summary: `ジョブ \`${check.kind}\` の結果が \`${status}\` でした。ログを確認してください。`,
        runUrl,
      });
      await upsertNightlyIssue(token, owner, repo, payload);
    }
  }
}

const isDirectEntry =
  process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;

if (isDirectEntry) {
  runCli().catch((err) => {
    process.stderr.write(`${err instanceof Error ? err.stack || err.message : String(err)}\n`);
    process.exitCode = 1;
  });
}
