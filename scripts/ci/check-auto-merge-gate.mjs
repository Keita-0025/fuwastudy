import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import {
  MAX_PR_FILES_HARD_LIMIT,
  detectAuthPinChanges,
  detectDestructiveSql,
  detectProtectedFiles,
  detectSuppressionDirectives,
  detectTestTampering,
  evaluateDiffSafety,
} from './diff-safety.mjs';
import {
  ensureLabelExists,
  fetchAllRestPages,
  fetchAllReviewThreads,
  fetchCiGateArtifactMeta,
  fetchCombinedStatuses,
  fetchLatestMainCiGateMeta,
  fetchNightlyLatestConclusion,
  fetchPackageScriptsAtRef,
  githubRequest,
} from './github-api.mjs';

export {
  MAX_PR_FILES_HARD_LIMIT,
  detectAuthPinChanges,
  detectDestructiveSql,
  detectProtectedFiles,
  detectSuppressionDirectives,
  detectTestTampering,
  evaluateDiffSafety,
};

export const GATE_COMMENT_MARKER = '<!-- fuwastudy-auto-merge-gate -->';
export const CI_GATE_META_PREFIX = '<!-- ci-gate-meta:';
export const CI_GATE_META_SUFFIX = '-->';
export const NEEDS_HUMAN_LABEL = 'needs-human';
export const NIGHTLY_AUTOFIX_LABEL = 'nightly-autofix';
export const CODERABBIT_ABSENT_TIMEOUT_MINUTES = 30;

const CODERABBIT_LOGINS = new Set(['coderabbitai', 'coderabbitai[bot]']);

const CODERABBIT_EXCLUDED_PATTERNS = [
  /^docs\//,
  /\.md$/i,
  /(^|\/)pnpm-lock\.yaml$/,
  /(^|\/)gen\//,
];

function isCodeRabbitLogin(login) {
  return typeof login === 'string' && CODERABBIT_LOGINS.has(login.toLowerCase());
}

function deduplicateLatestByKey(items, keyFn) {
  const latest = new Map();
  for (const item of items) {
    const key = keyFn(item);
    const prev = latest.get(key);
    if (!prev) {
      latest.set(key, item);
      continue;
    }
    const prevTime = Date.parse(prev.updated_at || prev.created_at || prev.completed_at || '') || 0;
    const curTime = Date.parse(item.updated_at || item.created_at || item.completed_at || '') || 0;
    const prevId = prev.id || 0;
    const curId = item.id || 0;
    if (curTime > prevTime || (curTime === prevTime && curId > prevId)) {
      latest.set(key, item);
    }
  }
  return [...latest.values()];
}

export function extractCiGateMeta(text) {
  if (typeof text !== 'string') {
    return null;
  }
  const start = text.indexOf(CI_GATE_META_PREFIX);
  if (start === -1) {
    return null;
  }
  const end = text.indexOf(CI_GATE_META_SUFFIX, start + CI_GATE_META_PREFIX.length);
  if (end === -1) {
    return null;
  }
  try {
    const parsed = JSON.parse(text.slice(start + CI_GATE_META_PREFIX.length, end).trim());
    return parsed && typeof parsed === 'object' ? parsed : null;
  } catch {
    return null;
  }
}

export function extractWorkflowRunIdFromUrl(detailsUrl) {
  if (typeof detailsUrl !== 'string') {
    return null;
  }
  const match = detailsUrl.match(/\/actions\/runs\/(\d+)/);
  return match ? Number(match[1]) : null;
}

export function areAllFilesExcludedByCodeRabbit(files) {
  return !Array.isArray(files) || files.length === 0
    ? true
    : files.every((file) => CODERABBIT_EXCLUDED_PATTERNS.some((re) => re.test(file.filename)));
}

function classifyCodeRabbitText(text) {
  const lower = (text || '').toLowerCase();
  if (/rate[\s_-]*limit|too many requests|quota exceeded|limit exceeded/.test(lower)) {
    return 'rate_limited';
  }
  if (/review skipped|no reviewable files|auto[- ]?review\s+(?:is\s+)?disabled/.test(lower)) {
    return 'skipped';
  }
  return null;
}

export function classifyCodeRabbitState({
  headSha,
  files = [],
  statuses = [],
  checkRuns = [],
  reviews = [],
  issueComments = [],
  headUpdatedAtIso,
  nowMs,
}) {
  if (areAllFilesExcludedByCodeRabbit(files)) {
    return {
      state: 'skipped',
      needsHuman: true,
      reason: '変更ファイルがすべて CodeRabbit 除外パスのみのため自動マージ対象外です',
    };
  }

  const crStatuses = deduplicateLatestByKey(
    statuses.filter((s) => /coderabbit/i.test(s.context || '')),
    (s) => (s.context || '').toLowerCase(),
  );
  const crChecks = deduplicateLatestByKey(
    checkRuns.filter((c) => /coderabbit/i.test(c.name || '') || isCodeRabbitLogin(c.app?.slug || '')),
    (c) => `${(c.app?.slug || '').toLowerCase()}:${(c.name || '').toLowerCase()}`,
  );
  const crHeadReviews = reviews.filter((r) => isCodeRabbitLogin(r.user?.login) && r.commit_id === headSha);

  const headUpdatedMs = Date.parse(headUpdatedAtIso || '');
  const crComments = issueComments.filter((c) => {
    if (!isCodeRabbitLogin(c.user?.login)) {
      return false;
    }
    if (!Number.isFinite(headUpdatedMs)) {
      return true;
    }
    const commentMs = Date.parse(c.updated_at || c.created_at || '');
    return !Number.isFinite(commentMs) || commentMs >= headUpdatedMs - 60000;
  });

  if (crStatuses.some((s) => s.state === 'pending') || crChecks.some((c) => c.status !== 'completed')) {
    return { state: 'pending', needsHuman: false, reason: 'CodeRabbit のレビュー実行中です' };
  }

  for (const item of [...crStatuses, ...crChecks]) {
    const desc = [item.description, item.output?.title, item.output?.summary].filter(Boolean).join(' ');
    const textState = classifyCodeRabbitText(desc);
    if (textState === 'rate_limited') {
      return { state: 'rate_limited', needsHuman: true, reason: 'CodeRabbit がレート制限に達したため人間確認が必要です' };
    }
    if (textState === 'skipped' || item.conclusion === 'skipped' || item.conclusion === 'neutral') {
      return { state: 'skipped', needsHuman: true, reason: 'CodeRabbit レビューがスキップされたため人間確認が必要です' };
    }
  }

  const latestComment = crComments.at(-1);
  if (latestComment) {
    const commentState = classifyCodeRabbitText(latestComment.body || '');
    if (commentState === 'rate_limited') {
      return { state: 'rate_limited', needsHuman: true, reason: 'CodeRabbit コメントでレート制限が報告されています' };
    }
    const hasCompletedReview =
      crHeadReviews.some((r) => r.state === 'APPROVED' || r.state === 'COMMENTED') ||
      crStatuses.some((s) => s.state === 'success') ||
      crChecks.some((c) => c.status === 'completed' && c.conclusion === 'success');
    if (commentState === 'skipped' && !hasCompletedReview) {
      return { state: 'skipped', needsHuman: true, reason: 'CodeRabbit コメントでレビューのスキップが報告されています' };
    }
  }

  const hasChangesRequested =
    crHeadReviews.some((r) => r.state === 'CHANGES_REQUESTED') ||
    crStatuses.some((s) => s.state === 'failure' || s.state === 'error') ||
    crChecks.some(
      (c) =>
        c.status === 'completed' &&
        (c.conclusion === 'failure' || c.conclusion === 'action_required' || c.conclusion === 'timed_out'),
    );
  if (hasChangesRequested) {
    return {
      state: 'changes',
      needsHuman: false,
      reason: 'CodeRabbit が最新コミットに対して変更要求または失敗ステータスを返しています',
    };
  }

  const latestHeadReview = crHeadReviews.at(-1);
  if (
    crStatuses.some((s) => s.state === 'success') ||
    crChecks.some((c) => c.status === 'completed' && c.conclusion === 'success') ||
    (latestHeadReview && (latestHeadReview.state === 'APPROVED' || latestHeadReview.state === 'COMMENTED'))
  ) {
    return { state: 'approved', needsHuman: false, reason: 'CodeRabbit レビュー完了' };
  }

  const elapsedMinutes = Number.isFinite(headUpdatedMs) ? (nowMs - headUpdatedMs) / 60000 : Infinity;
  if (elapsedMinutes >= CODERABBIT_ABSENT_TIMEOUT_MINUTES) {
    return {
      state: 'absent',
      needsHuman: true,
      reason: `最新コミットに対する CodeRabbit レビューが ${CODERABBIT_ABSENT_TIMEOUT_MINUTES} 分以上確認できないため人間確認が必要です`,
    };
  }
  return { state: 'absent', needsHuman: false, reason: 'CodeRabbit レビューの開始を待機中です' };
}

export function evaluateReviewThreads({ reviews = [], reviewThreads = [], threadsTruncated = false }) {
  if (threadsTruncated) {
    return {
      ok: false,
      needsHuman: true,
      reasons: ['review threads のページネーション取得が未完了のため Fail-Closed で停止します'],
    };
  }

  const issues = [];
  let needsHuman = false;
  const latestByReviewer = new Map();
  for (const review of reviews) {
    const login = review.user?.login;
    if (login && (review.state === 'APPROVED' || review.state === 'CHANGES_REQUESTED')) {
      latestByReviewer.set(login.toLowerCase(), review.state);
    }
  }
  for (const [login, state] of latestByReviewer.entries()) {
    if (state === 'CHANGES_REQUESTED') {
      issues.push(`レビュアー ${login} が CHANGES_REQUESTED のままです`);
    }
  }

  let unresolvedCount = 0;
  for (const thread of reviewThreads) {
    if (!thread.isResolved) {
      unresolvedCount += 1;
      continue;
    }
    const comments = thread.comments?.nodes || [];
    if (!isCodeRabbitLogin(comments[0]?.author?.login || '')) {
      continue;
    }
    const resolvedByCodeRabbit = isCodeRabbitLogin(thread.resolvedBy?.login || '');
    const isOutdated = Boolean(thread.isOutdated);
    const hasAddressingReply = comments.slice(1).some((c) => {
      return (c.body || '').trim().length > 0 && !isCodeRabbitLogin(c.author?.login || '');
    });
    if (!resolvedByCodeRabbit && !isOutdated && !hasAddressingReply) {
      needsHuman = true;
      issues.push(
        `CodeRabbit スレッドの無断 self-resolve を検出しました（返信・後続コミット修正なし）: ${thread.path || 'unknown'}`,
      );
    }
  }
  if (unresolvedCount > 0) {
    issues.push(`未解決のレビューコメントが ${unresolvedCount} 件残っています`);
  }
  return { ok: issues.length === 0, needsHuman, reasons: issues };
}

function isForkPullRequest(pr) {
  if (!pr.head?.repo || !pr.base?.repo) {
    return false;
  }
  return Boolean(pr.head.repo.fork) || pr.head.repo.full_name !== pr.base.repo.full_name;
}

export function evaluateAutoMergeGate(input) {
  const {
    pr,
    currentMainHeadSha,
    ciGateCheckRun,
    ciGateMeta = null,
    baseTestCounts = null,
    nightlyLatestConclusion = null,
    files,
    filesTruncated = false,
    packageScriptsDiffs = {},
    statuses = [],
    checkRuns = [],
    reviews = [],
    issueComments = [],
    reviewThreads = [],
    threadsTruncated = false,
    nowMs = Date.now(),
  } = input;

  if (!pr || pr.state !== 'open') {
    return { action: 'skip', shouldMerge: false, needsHuman: false, reasons: ['PR はオープン状態ではありません'] };
  }
  if (pr.draft) {
    return { action: 'skip', shouldMerge: false, needsHuman: false, reasons: ['Draft PR のため自動マージ対象外です'] };
  }

  const labels = (pr.labels || []).map((l) => (typeof l === 'string' ? l : l.name));
  if (labels.includes(NEEDS_HUMAN_LABEL)) {
    return {
      action: 'skip',
      shouldMerge: false,
      needsHuman: false,
      reasons: ['needs-human ラベルが付与されているため人間確認完了まで自動マージを停止しています'],
    };
  }
  if (pr.head?.repo === null || isForkPullRequest(pr)) {
    return {
      action: 'needs_human',
      shouldMerge: false,
      needsHuman: true,
      reasons: ['外部フォーク PR のため Fail-Closed で自動マージ対象外です'],
    };
  }

  const isNightlyAutofix = labels.includes(NIGHTLY_AUTOFIX_LABEL);
  const blockingReasons = [];
  const waitingReasons = [];
  let needsHuman = false;

  if (pr.mergeable === false || pr.mergeable_state === 'dirty' || pr.mergeable_state === 'conflicting') {
    waitingReasons.push('PR にマージコンフリクトがあります');
  } else if (pr.mergeable === null) {
    waitingReasons.push('GitHub がマージ可否を計算中です');
  }

  if (nightlyLatestConclusion !== null && nightlyLatestConclusion !== 'success' && !isNightlyAutofix) {
    waitingReasons.push(
      `Nightly CI が失敗状態 (${nightlyLatestConclusion}) のため nightly-autofix 以外の自動マージを停止しています`,
    );
  }

  let headTestCounts = null;
  const isUntrustedCheckApp = ciGateCheckRun?.app?.slug && ciGateCheckRun.app.slug !== 'github-actions';
  if (!ciGateCheckRun || isUntrustedCheckApp || ciGateCheckRun.status !== 'completed') {
    waitingReasons.push('最新コミットの ci-gate が完了していません');
  } else if (ciGateCheckRun.conclusion !== 'success') {
    waitingReasons.push(`最新コミットの ci-gate が成功していません (${ciGateCheckRun.conclusion})`);
  } else {
    const meta =
      ciGateMeta ||
      extractCiGateMeta(ciGateCheckRun.output?.summary || '') ||
      extractCiGateMeta(ciGateCheckRun.output?.text || '');
    if (!meta || !meta.base_sha) {
      needsHuman = true;
      blockingReasons.push('ci-gate メタデータ (base_sha) を確認できませんでした（Fail-Closed）');
    } else if (meta.head_sha && meta.head_sha !== pr.head.sha) {
      needsHuman = true;
      blockingReasons.push(
        `ci-gate メタデータの head_sha (${meta.head_sha.slice(0, 7)}) が最新コミット (${pr.head.sha.slice(0, 7)}) と不一致です`,
      );
    } else if (meta.base_sha !== currentMainHeadSha) {
      waitingReasons.push(
        `ci-gate 実行時の base_sha (${meta.base_sha.slice(0, 7)}) が現在の main HEAD (${(currentMainHeadSha || '').slice(0, 7)}) と一致しません（stale base）`,
      );
    }
    if (meta?.tests) {
      headTestCounts = meta.tests;
    }
  }

  const diffViolations = evaluateDiffSafety({
    files,
    expectedFileCount: pr.changed_files,
    filesTruncated,
    packageScriptsDiffs,
    testCountComparison: baseTestCounts && headTestCounts ? { base: baseTestCounts, head: headTestCounts } : null,
  });
  if (diffViolations.length > 0) {
    needsHuman = true;
    blockingReasons.push(...diffViolations);
  }

  const codeRabbit = classifyCodeRabbitState({
    headSha: pr.head.sha,
    files,
    statuses,
    checkRuns,
    reviews,
    issueComments,
    headUpdatedAtIso: pr.head_updated_at || pr.updated_at,
    nowMs,
  });
  if (codeRabbit.state !== 'approved') {
    if (codeRabbit.needsHuman) {
      needsHuman = true;
      blockingReasons.push(codeRabbit.reason);
    } else {
      waitingReasons.push(codeRabbit.reason);
    }
  }

  const threadResult = evaluateReviewThreads({ reviews, reviewThreads, threadsTruncated });
  if (!threadResult.ok) {
    if (threadResult.needsHuman) {
      needsHuman = true;
      blockingReasons.push(...threadResult.reasons);
    } else {
      waitingReasons.push(...threadResult.reasons);
    }
  }

  if (needsHuman) {
    return {
      action: 'needs_human',
      shouldMerge: false,
      needsHuman: true,
      codeRabbitState: codeRabbit.state,
      reasons: [...blockingReasons, ...waitingReasons],
    };
  }
  if (waitingReasons.length > 0 || blockingReasons.length > 0) {
    return {
      action: 'wait',
      shouldMerge: false,
      needsHuman: false,
      codeRabbitState: codeRabbit.state,
      reasons: [...blockingReasons, ...waitingReasons],
    };
  }
  return { action: 'merge', shouldMerge: true, needsHuman: false, codeRabbitState: codeRabbit.state, reasons: [] };
}

export function formatGateComment(headSha, reasons) {
  return [
    GATE_COMMENT_MARKER,
    `### Auto-merge 安全ゲート停止（\`${headSha.slice(0, 7)}\`）`,
    '',
    'Fail-Closed 判定により自動マージを停止し、`needs-human` ラベルを付与しました。人間による確認が必要です：',
    '',
    ...reasons.map((reason) => `- ${reason}`),
  ].join('\n');
}

async function upsertNeedsHumanNotice(token, owner, repo, prNumber, headSha, reasons, issueComments) {
  await ensureLabelExists(token, owner, repo, NEEDS_HUMAN_LABEL, 'd93f0b', 'Auto-merge gate stopped; requires human review');
  await githubRequest(token, `/repos/${owner}/${repo}/issues/${prNumber}/labels`, {
    method: 'POST',
    body: JSON.stringify({ labels: [NEEDS_HUMAN_LABEL] }),
  });

  const body = formatGateComment(headSha, reasons);
  const existing = issueComments.find(
    (c) =>
      typeof c.body === 'string' &&
      c.body.includes(GATE_COMMENT_MARKER) &&
      (!c.user || c.user.type === 'Bot'),
  );
  if (existing) {
    if (existing.body === body) {
      return;
    }
    await githubRequest(token, `/repos/${owner}/${repo}/issues/comments/${existing.id}`, {
      method: 'PATCH',
      body: JSON.stringify({ body }),
    });
    return;
  }
  await githubRequest(token, `/repos/${owner}/${repo}/issues/${prNumber}/comments`, {
    method: 'POST',
    body: JSON.stringify({ body }),
  });
}

async function evaluateAndProcessPr({
  token,
  mergeToken,
  owner,
  repo,
  prNumber,
  defaultBranch,
  currentMainHeadSha,
  nightlyLatestConclusion,
  baseTestCounts,
  dryRun,
}) {
  const pr = await githubRequest(token, `/repos/${owner}/${repo}/pulls/${prNumber}`);
  if (pr.state !== 'open' || pr.draft || pr.base?.ref !== defaultBranch) {
    process.stdout.write(`PR #${prNumber}: skipped (state=${pr.state}, draft=${pr.draft}, base=${pr.base?.ref})\n`);
    return false;
  }

  const headSha = pr.head.sha;
  const [filesRes, statuses, checksRes, reviewsRes, commentsRes, threadsRes, commitRes] = await Promise.all([
    fetchAllRestPages(token, `/repos/${owner}/${repo}/pulls/${prNumber}/files`),
    fetchCombinedStatuses(token, owner, repo, headSha),
    fetchAllRestPages(token, `/repos/${owner}/${repo}/commits/${headSha}/check-runs`, (d) => d.check_runs || []),
    fetchAllRestPages(token, `/repos/${owner}/${repo}/pulls/${prNumber}/reviews`),
    fetchAllRestPages(token, `/repos/${owner}/${repo}/issues/${prNumber}/comments`),
    fetchAllReviewThreads(token, owner, repo, prNumber),
    githubRequest(token, `/repos/${owner}/${repo}/commits/${headSha}`),
  ]);

  const ciGateCheckRun =
    checksRes.items
      .filter((c) => c.name === 'ci-gate' && (!c.app?.slug || c.app.slug === 'github-actions'))
      .sort((a, b) => (b.id || 0) - (a.id || 0))[0] || null;
  const expectedRunId = extractWorkflowRunIdFromUrl(ciGateCheckRun?.details_url);
  const ciGateMeta = await fetchCiGateArtifactMeta(token, owner, repo, headSha, expectedRunId);

  const packageScriptsDiffs = {};
  for (const file of filesRes.items) {
    if (/(^|\/)package\.json$/.test(file.filename)) {
      const [baseScripts, headScripts] = await Promise.all([
        fetchPackageScriptsAtRef(token, owner, repo, file.filename, pr.base.sha),
        fetchPackageScriptsAtRef(token, owner, repo, file.filename, headSha),
      ]);
      if (baseScripts && headScripts) {
        packageScriptsDiffs[file.filename] = { base: baseScripts, head: headScripts };
      } else {
        packageScriptsDiffs[file.filename] = { fetchFailed: true };
      }
    }
  }

  const headCommittedAt =
    commitRes?.commit?.committer?.date || commitRes?.commit?.author?.date || pr.updated_at;

  const decision = evaluateAutoMergeGate({
    pr: { ...pr, head_updated_at: headCommittedAt },
    currentMainHeadSha,
    ciGateCheckRun,
    ciGateMeta,
    baseTestCounts,
    nightlyLatestConclusion,
    files: filesRes.items,
    filesTruncated: filesRes.truncated,
    packageScriptsDiffs,
    statuses,
    checkRuns: checksRes.items,
    reviews: reviewsRes.items,
    issueComments: commentsRes.items,
    reviewThreads: threadsRes.threads,
    threadsTruncated: threadsRes.truncated,
  });

  process.stdout.write(
    `PR #${prNumber} (${headSha.slice(0, 7)}): action=${decision.action} coderabbit=${decision.codeRabbitState || 'n/a'} reasons=${JSON.stringify(decision.reasons)}\n`,
  );

  if (dryRun) {
    return false;
  }
  if (decision.action === 'needs_human') {
    await upsertNeedsHumanNotice(token, owner, repo, prNumber, headSha, decision.reasons, commentsRes.items);
    return false;
  }
  if (decision.action === 'merge') {
    execFileSync(
      'gh',
      ['pr', 'merge', String(prNumber), '--squash', '--match-head-commit', headSha, '--repo', `${owner}/${repo}`],
      { stdio: 'inherit', env: { ...process.env, GH_TOKEN: mergeToken } },
    );
    return true;
  }
  return false;
}

async function runCli() {
  const token = process.env.GITHUB_TOKEN;
  const mergeToken = process.env.MERGE_TOKEN || token;
  const repository = process.env.GITHUB_REPOSITORY;
  const defaultBranch = process.env.DEFAULT_BRANCH || 'main';
  const targetPr = process.env.TARGET_PR_NUMBER ? Number(process.env.TARGET_PR_NUMBER) : null;
  const dryRun = process.env.DRY_RUN === 'true';

  if (!token || !repository || !repository.includes('/')) {
    throw new Error('GITHUB_TOKEN and GITHUB_REPOSITORY (owner/repo) are required');
  }

  const [owner, repo] = repository.split('/');
  const mainBranch = await githubRequest(token, `/repos/${owner}/${repo}/branches/${encodeURIComponent(defaultBranch)}`);
  const currentMainHeadSha = mainBranch.commit.sha;
  const [nightlyLatestConclusion, baseMeta] = await Promise.all([
    fetchNightlyLatestConclusion(token, owner, repo, defaultBranch),
    fetchLatestMainCiGateMeta(token, owner, repo, defaultBranch, currentMainHeadSha),
  ]);

  let prNumbers = [];
  if (targetPr && Number.isInteger(targetPr) && targetPr > 0) {
    prNumbers = [targetPr];
  } else {
    const openPrs = await fetchAllRestPages(
      token,
      `/repos/${owner}/${repo}/pulls?state=open&base=${encodeURIComponent(defaultBranch)}`,
    );
    prNumbers = openPrs.items.filter((p) => !p.draft).map((p) => p.number);
  }

  let hadError = false;
  for (const prNumber of prNumbers) {
    try {
      const merged = await evaluateAndProcessPr({
        token,
        mergeToken,
        owner,
        repo,
        prNumber,
        defaultBranch,
        currentMainHeadSha,
        nightlyLatestConclusion,
        baseTestCounts: baseMeta?.tests || null,
        dryRun,
      });
      if (merged) {
        break;
      }
    } catch (err) {
      hadError = true;
      process.stderr.write(`PR #${prNumber} evaluation failed: ${err instanceof Error ? err.stack || err.message : String(err)}\n`);
    }
  }
  if (hadError) {
    process.exitCode = 1;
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
