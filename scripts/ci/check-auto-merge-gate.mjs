import { execFileSync } from 'node:child_process';
import { pathToFileURL } from 'node:url';
import {
  MAX_PR_FILES_HARD_LIMIT, detectAuthPinChanges, detectDestructiveSql, detectProtectedFiles,
  detectSuppressionDirectives, detectTestTampering, evaluateDiffSafety,
} from './diff-safety.mjs';
import {
  ensureLabelExists, fetchAllRestPages, fetchAllReviewThreads, fetchCiGateArtifactMeta,
  fetchCombinedStatuses, fetchLatestMainCiGateMeta, fetchNightlyLatestConclusion,
  fetchPackageScriptsAtRef, githubRequest,
} from './github-api.mjs';

export {
  MAX_PR_FILES_HARD_LIMIT, detectAuthPinChanges, detectDestructiveSql, detectProtectedFiles,
  detectSuppressionDirectives, detectTestTampering, evaluateDiffSafety,
};

export const GATE_COMMENT_MARKER = '<!-- fuwastudy-auto-merge-gate -->';
export const CI_GATE_META_PREFIX = '<!-- ci-gate-meta:';
export const CI_GATE_META_SUFFIX = '-->';
export const NEEDS_HUMAN_LABEL = 'needs-human';
export const NIGHTLY_AUTOFIX_LABEL = 'nightly-autofix';
export const CODERABBIT_ABSENT_TIMEOUT_MINUTES = 30;
export const LOCAL_REVIEW_LGTM_PATTERN = /^<!--\s*local-review-lgtm\s+sha:([0-9a-fA-F]{40})\s*-->[ \t]*$/i;

const FULL_HEX_SHA_PATTERN = /^[0-9a-fA-F]{40}$/;
const CODERABBIT_LOGINS = new Set(['coderabbitai', 'coderabbitai[bot]']);
const DETAILS_TAG_PATTERN = /<details(?:\s[^<>]*)?>|<\/details\s*>/gi;
const EXPLICIT_SKIP_PATTERN = /no reviewable files|auto[- ]?(?:incremental\s+)?reviews?\s+(?:(?:is|are)\s+)?disabled/i;
const CR_SUMMARIZE_LINE = /^<!--\s*this is an auto-generated comment:\s*summarize\b[^>]*-->[ \t]*$/i;
const CR_RATE_LIMIT_START_LINE = /^<!--\s*this is an auto-generated comment:\s*rate[\s-]+limited\b[^>]*-->[ \t]*$/i;
const CR_RATE_LIMIT_END_LINE = /^<!--\s*end of auto-generated comment:\s*rate[\s-]+limited\b[^>]*-->[ \t]*$/i;
const CR_SKIP_REVIEW_START_LINE = /^<!--\s*this is an auto-generated comment:\s*skip[\s-]+review\b[^>]*-->[ \t]*$/i;
const CR_SKIP_REVIEW_END_LINE = /^<!--\s*end of auto-generated comment:\s*skip[\s-]+review\b[^>]*-->[ \t]*$/i;
const CR_WALKTHROUGH_START_LINE = /^<!--\s*walkthrough_start\s*-->[ \t]*$/i;
const CR_WALKTHROUGH_END_LINE = /^<!--\s*walkthrough_end\s*-->[ \t]*$/i;
const CODERABBIT_EXCLUDED_PATTERNS = [/^docs\//, /\.md$/i, /(^|\/)pnpm-lock\.yaml$/, /(^|\/)gen\//];

function isCodeRabbitLogin(login) {
  return typeof login === 'string' && CODERABBIT_LOGINS.has(login.toLowerCase());
}

function consumeIndentColumns(str, width) {
  let col = 0;
  let i = 0;
  while (i < str.length && col < width) {
    if (str[i] === ' ') { col += 1; i += 1; }
    else if (str[i] === '\t') { col += 4 - (col % 4); i += 1; }
    else { return null; }
  }
  return col < width ? null : ' '.repeat(col - width) + str.slice(i);
}

function parseContainerPrefix(line) {
  const layers = [];
  let pos = 0;
  while (pos < line.length) {
    const rest = line.slice(pos);
    const qm = rest.match(/^ {0,3}> ?/);
    if (qm) { layers.push({ kind: 'quote' }); pos += qm[0].length; continue; }
    const lm = rest.match(/^ {0,3}(?:[-+*]|\d{1,9}[.)]) {1,4}(?=\S)/);
    if (lm) { layers.push({ kind: 'list', width: lm[0].length }); pos += lm[0].length; continue; }
    break;
  }
  return { layers, rest: line.slice(pos) };
}

function updateFenceState(line, activeFence) {
  if (!activeFence) {
    const { layers, rest } = parseContainerPrefix(line);
    const m = rest.match(/^ {0,3}(`{3,}|~{3,})(.*)$/);
    if (!m || (m[1][0] === '`' && m[2].includes('`'))) { return { fence: null, isFenceLine: false }; }
    return { fence: { char: m[1][0], len: m[1].length, layers }, isFenceLine: true };
  }
  let rest = line;
  for (const layer of activeFence.layers) {
    if (layer.kind === 'quote') {
      const qm = rest.match(/^ {0,3}> ?/);
      if (!qm) { return updateFenceState(line, null); }
      rest = rest.slice(qm[0].length);
    } else {
      if (/^[ \t]*$/.test(rest)) { return { fence: activeFence, isFenceLine: false }; }
      const next = consumeIndentColumns(rest, layer.width);
      if (next === null) { return updateFenceState(line, null); }
      rest = next;
    }
  }
  const m = rest.match(/^ {0,3}(`{3,}|~{3,})[ \t]*$/);
  if (m && m[1][0] === activeFence.char && m[1].length >= activeFence.len) { return { fence: null, isFenceLine: true }; }
  return { fence: activeFence, isFenceLine: false };
}

function stripInlineCodeSpans(line) {
  const runs = [];
  for (let i = 0; i < line.length; ) {
    if (line[i] !== '`') { i += 1; continue; }
    const start = i;
    while (i < line.length && line[i] === '`') { i += 1; }
    runs.push({ start, end: i, len: i - start });
  }
  if (runs.length < 2) { return line; }
  const byLen = new Map();
  for (let idx = 0; idx < runs.length; idx += 1) {
    const list = byLen.get(runs[idx].len);
    if (list) { list.push(idx); } else { byLen.set(runs[idx].len, [idx]); }
  }
  const cursors = new Map();
  let out = '';
  let pos = 0;
  for (let idx = 0; idx < runs.length; ) {
    const open = runs[idx];
    const list = byLen.get(open.len);
    let c = cursors.get(open.len) || 0;
    while (c < list.length && list[c] <= idx) { c += 1; }
    cursors.set(open.len, c);
    if (c < list.length) {
      out += line.slice(pos, open.start);
      pos = runs[list[c]].end;
      idx = list[c] + 1;
    } else {
      idx += 1;
    }
  }
  return out + line.slice(pos);
}

function hasStandaloneLgtmMarker(body, expectedSha) {
  let activeFence = null;
  for (const line of body.split(/\r?\n/)) {
    const fenceState = updateFenceState(line, activeFence);
    activeFence = fenceState.fence;
    if (fenceState.isFenceLine || activeFence) {
      continue;
    }
    const match = line.match(LOCAL_REVIEW_LGTM_PATTERN);
    if (match && match[1].toLowerCase() === expectedSha) {
      return true;
    }
  }
  return false;
}

export function hasValidLocalReviewLgtm({ headSha, repoOwner, issueComments = [], commentsTruncated = false }) {
  if (
    commentsTruncated || typeof headSha !== 'string' || !FULL_HEX_SHA_PATTERN.test(headSha) ||
    typeof repoOwner !== 'string' || repoOwner.trim().length === 0 || !Array.isArray(issueComments) || issueComments.length === 0
  ) {
    return false;
  }
  const expectedSha = headSha.toLowerCase();
  const expectedOwner = repoOwner.trim().toLowerCase();
  for (const comment of issueComments) {
    if (!comment || comment.author_association !== 'OWNER') { continue; }
    const login = comment.user?.login;
    if (typeof login !== 'string' || login.toLowerCase() !== expectedOwner) { continue; }
    if (typeof comment.body === 'string' && comment.body.length > 0 && hasStandaloneLgtmMarker(comment.body, expectedSha)) {
      return true;
    }
  }
  return false;
}

function buildRateLimitedCodeRabbitResult({ headSha, repoOwner, issueComments, commentsTruncated }) {
  if (hasValidLocalReviewLgtm({ headSha, repoOwner, issueComments, commentsTruncated })) {
    return { state: 'approved_via_local_fallback', needsHuman: false, reason: 'CodeRabbit レート制限中のためオーナーのローカル独立レビュー LGTM を確認しました' };
  }
  return {
    state: 'rate_limited',
    needsHuman: false,
    reason: `CodeRabbit がレート制限中です（ローカル独立レビュー LGTM コメント <!-- local-review-lgtm sha:${headSha} --> をオーナーが投稿するか、制限解除後に再レビューすると自動マージされます）`,
  };
}

function deduplicateLatestByKey(items, keyFn) {
  const latest = new Map();
  for (const item of items) {
    const key = keyFn(item);
    const prev = latest.get(key);
    if (!prev) { latest.set(key, item); continue; }
    const prevTime = Date.parse(prev.updated_at || prev.created_at || prev.completed_at || '') || 0;
    const curTime = Date.parse(item.updated_at || item.created_at || item.completed_at || '') || 0;
    if (curTime > prevTime || (curTime === prevTime && (item.id || 0) > (prev.id || 0))) { latest.set(key, item); }
  }
  return [...latest.values()];
}

function selectLatestComment(comments) {
  let latest = null;
  let latestTime = -Infinity;
  let latestId = -Infinity;
  for (const c of comments) {
    const parsed = Date.parse(c.updated_at || c.created_at || '');
    const timeVal = Number.isFinite(parsed) ? parsed : 0;
    const idVal = typeof c.id === 'number' ? c.id : 0;
    if (!latest || timeVal > latestTime || (timeVal === latestTime && idVal >= latestId)) {
      latest = c;
      latestTime = timeVal;
      latestId = idVal;
    }
  }
  return latest;
}

export function extractCiGateMeta(text) {
  if (typeof text !== 'string') { return null; }
  const start = text.indexOf(CI_GATE_META_PREFIX);
  const end = start === -1 ? -1 : text.indexOf(CI_GATE_META_SUFFIX, start + CI_GATE_META_PREFIX.length);
  if (start === -1 || end === -1) { return null; }
  try {
    const parsed = JSON.parse(text.slice(start + CI_GATE_META_PREFIX.length, end).trim());
    return parsed && typeof parsed === 'object' ? parsed : null;
  } catch {
    return null;
  }
}

export function extractWorkflowRunIdFromUrl(detailsUrl) {
  const match = typeof detailsUrl === 'string' ? detailsUrl.match(/\/actions\/runs\/(\d+)/) : null;
  return match ? Number(match[1]) : null;
}

export function areAllFilesExcludedByCodeRabbit(files) {
  return !Array.isArray(files) || files.length === 0 ? true : files.every((file) => CODERABBIT_EXCLUDED_PATTERNS.some((re) => re.test(file.filename)));
}

function classifyCodeRabbitComment(text) {
  let activeFence = null;
  let inWalkthrough = false;
  let detailsDepth = 0;
  let hasSummarizeHeader = false;
  let hasRateLimitStart = false;
  let hasRateLimitBlock = false;
  let inSkipReviewBlock = false;
  let hasSkipReviewBlock = false;
  const skipReviewLines = [];
  const nonFenceLines = [];
  const topLevelLines = [];

  for (const line of (text || '').split(/\r?\n/)) {
    const fenceState = updateFenceState(line, activeFence);
    activeFence = fenceState.fence;
    if (fenceState.isFenceLine || activeFence) { continue; }
    nonFenceLines.push(line);

    if (inWalkthrough) {
      if (CR_WALKTHROUGH_END_LINE.test(line)) { inWalkthrough = false; }
      continue;
    }
    if (CR_WALKTHROUGH_START_LINE.test(line)) {
      inWalkthrough = true;
      continue;
    }
    if (inSkipReviewBlock) { skipReviewLines.push(line); }

    const detailsTags = stripInlineCodeSpans(line).match(DETAILS_TAG_PATTERN) || [];
    const wasInDetails = detailsDepth > 0;
    for (const tag of detailsTags) {
      detailsDepth = tag[1] === '/' ? Math.max(0, detailsDepth - 1) : detailsDepth + 1;
    }
    if (wasInDetails || detailsTags.length > 0) { continue; }
    topLevelLines.push(line);

    if (CR_SUMMARIZE_LINE.test(line)) { hasSummarizeHeader = true; }
    else if (CR_RATE_LIMIT_START_LINE.test(line)) { hasRateLimitStart = true; }
    else if (hasRateLimitStart && CR_RATE_LIMIT_END_LINE.test(line)) { hasRateLimitBlock = true; }
    else if (CR_SKIP_REVIEW_START_LINE.test(line)) { inSkipReviewBlock = true; }
    else if (inSkipReviewBlock && CR_SKIP_REVIEW_END_LINE.test(line)) {
      inSkipReviewBlock = false;
      hasSkipReviewBlock = true;
    }
  }

  const hasSkipReview = hasSkipReviewBlock || inSkipReviewBlock;
  const skipReviewText = skipReviewLines.join('\n');
  const skipBlockExplicit = hasSkipReview && (EXPLICIT_SKIP_PATTERN.test(skipReviewText) || !/rate[\s_-]*limit/i.test(skipReviewText));
  if (hasSummarizeHeader) {
    if (skipBlockExplicit) { return 'skipped_explicit'; }
    if (hasRateLimitBlock) { return 'rate_limited'; }
    return hasSkipReview ? 'skipped' : null;
  }
  if (skipBlockExplicit) { return 'skipped_explicit'; }
  if (hasRateLimitStart) { return 'rate_limited'; }
  const nonFenceLower = nonFenceLines.join('\n').toLowerCase();
  if (EXPLICIT_SKIP_PATTERN.test(nonFenceLower)) { return 'skipped_explicit'; }
  const topLevelLower = topLevelLines.join('\n').toLowerCase();
  if (/(?:^|\n) {0,3}(?:#{1,6}[ \t]*|\*{1,2})?(?:review[ \t]+skipped\b[^\n]*rate[ \t-]+limit|review[ \t]+rate[ \t-]+limited|rate[ \t-]+limit[ \t]+(?:exceeded|reached))/.test(topLevelLower)) {
    return 'rate_limited';
  }
  return hasSkipReview || /review skipped/.test(nonFenceLower) ? 'skipped' : null;
}

function classifyCodeRabbitText(text, { strictComment = false } = {}) {
  if (strictComment) {
    return classifyCodeRabbitComment(text);
  }
  const lower = (text || '').toLowerCase();
  if (EXPLICIT_SKIP_PATTERN.test(lower)) {
    return 'skipped_explicit';
  }
  if (/rate[\s_-]*limit|too many requests|quota exceeded|limit exceeded/.test(lower)) {
    return 'rate_limited';
  }
  return /review skipped/.test(lower) ? 'skipped' : null;
}

export function classifyCodeRabbitState({
  headSha, files = [], statuses = [], checkRuns = [], reviews = [],
  issueComments = [], commentsTruncated = false, repoOwner = null, headUpdatedAtIso, nowMs,
}) {
  if (areAllFilesExcludedByCodeRabbit(files)) {
    return { state: 'skipped', needsHuman: true, reason: '変更ファイルがすべて CodeRabbit 除外パスのみのため自動マージ対象外です' };
  }

  const normalizedHeadSha = typeof headSha === 'string' && headSha.length > 0 ? headSha.toLowerCase() : null;
  const crStatuses = deduplicateLatestByKey(statuses.filter((s) => /coderabbit/i.test(s.context || '')), (s) => (s.context || '').toLowerCase());
  const crChecks = deduplicateLatestByKey(
    checkRuns.filter((c) => /coderabbit/i.test(c.name || '') || isCodeRabbitLogin(c.app?.slug || '')),
    (c) => `${(c.app?.slug || '').toLowerCase()}:${(c.name || '').toLowerCase()}`,
  );
  const crHeadReviews = reviews.filter(
    (r) => isCodeRabbitLogin(r.user?.login) && typeof r.commit_id === 'string' && normalizedHeadSha !== null && r.commit_id.toLowerCase() === normalizedHeadSha,
  );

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

  let latestHeadDecision = null;
  for (const r of crHeadReviews) {
    if (r.state === 'APPROVED' || r.state === 'CHANGES_REQUESTED') {
      latestHeadDecision = r.state;
    }
  }

  let hasNonRateLimitFailure = latestHeadDecision === 'CHANGES_REQUESTED';
  const hasHeadApproved = latestHeadDecision === 'APPROVED';
  let hasExplicitSkipped = false;
  let hasStatusOrCheckRateLimited = false;
  let hasGenericSkipped = false;
  let hasCompletedSignal = crHeadReviews.some((r) => r.state === 'APPROVED' || r.state === 'COMMENTED');

  for (const item of [...crStatuses, ...crChecks]) {
    const desc = [item.description, item.output?.title, item.output?.summary].filter(Boolean).join(' ');
    const textState = classifyCodeRabbitText(desc);
    const isFailure =
      item.state === 'failure' ||
      item.state === 'error' ||
      (item.status === 'completed' && (item.conclusion === 'failure' || item.conclusion === 'action_required' || item.conclusion === 'timed_out'));
    const isSuccess = item.state === 'success' || (item.status === 'completed' && item.conclusion === 'success');

    if (textState === 'skipped_explicit') {
      hasExplicitSkipped = true;
    } else if (textState === 'rate_limited') {
      hasStatusOrCheckRateLimited = true;
    } else if (isFailure) {
      hasNonRateLimitFailure = true;
    } else if (textState === 'skipped' || item.conclusion === 'skipped' || item.conclusion === 'neutral') {
      hasGenericSkipped = true;
    } else if (isSuccess) {
      hasCompletedSignal = true;
    }
  }

  if (hasNonRateLimitFailure) {
    return { state: 'changes', needsHuman: false, reason: 'CodeRabbit が最新コミットに対して変更要求または失敗ステータスを返しています' };
  }
  if (hasExplicitSkipped) {
    return { state: 'skipped', needsHuman: true, reason: 'CodeRabbit レビューがスキップされたため人間確認が必要です' };
  }

  const latestComment = selectLatestComment(crComments);
  const latestCommentState = latestComment ? classifyCodeRabbitText(latestComment.body || '', { strictComment: true }) : null;

  if (hasHeadApproved) {
    return { state: 'approved', needsHuman: false, reason: 'CodeRabbit レビュー完了' };
  }
  if (latestCommentState === 'skipped_explicit' && (hasStatusOrCheckRateLimited || !hasCompletedSignal)) {
    return { state: 'skipped', needsHuman: true, reason: 'CodeRabbit コメントでレビューのスキップが報告されています' };
  }
  if (hasStatusOrCheckRateLimited) {
    return buildRateLimitedCodeRabbitResult({ headSha, repoOwner, issueComments, commentsTruncated });
  }
  if (hasGenericSkipped) {
    if (latestCommentState === 'rate_limited' && !hasCompletedSignal) {
      return buildRateLimitedCodeRabbitResult({ headSha, repoOwner, issueComments, commentsTruncated });
    }
    return { state: 'skipped', needsHuman: true, reason: 'CodeRabbit レビューがスキップされたため人間確認が必要です' };
  }
  if (hasCompletedSignal) {
    return { state: 'approved', needsHuman: false, reason: 'CodeRabbit レビュー完了' };
  }
  if (latestCommentState === 'rate_limited') {
    return buildRateLimitedCodeRabbitResult({ headSha, repoOwner, issueComments, commentsTruncated });
  }
  if (latestCommentState === 'skipped') {
    return { state: 'skipped', needsHuman: true, reason: 'CodeRabbit コメントでレビューのスキップが報告されています' };
  }

  const elapsedMinutes = Number.isFinite(headUpdatedMs) ? (nowMs - headUpdatedMs) / 60000 : Infinity;
  if (elapsedMinutes >= CODERABBIT_ABSENT_TIMEOUT_MINUTES) {
    return { state: 'absent', needsHuman: true, reason: `最新コミットに対する CodeRabbit レビューが ${CODERABBIT_ABSENT_TIMEOUT_MINUTES} 分以上確認できないため人間確認が必要です` };
  }
  return { state: 'absent', needsHuman: false, reason: 'CodeRabbit レビューの開始を待機中です' };
}

export function evaluateReviewThreads({
  reviews = [],
  reviewThreads = [],
  threadsTruncated = false,
  headSha = null,
  allowStaleCodeRabbitChangesRequested = false,
}) {
  if (threadsTruncated) {
    return {
      ok: false,
      needsHuman: true,
      reasons: ['review threads のページネーション取得が未完了のため Fail-Closed で停止します'],
    };
  }

  const issues = [];
  const threadIssues = [];
  let needsHuman = false;
  let unresolvedCount = 0;
  let hasUnauthorizedSelfResolve = false;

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
      hasUnauthorizedSelfResolve = true;
      threadIssues.push(
        `CodeRabbit スレッドの無断 self-resolve を検出しました（返信・後続コミット修正なし）: ${thread.path || 'unknown'}`,
      );
    }
  }
  if (unresolvedCount > 0) {
    threadIssues.push(`未解決のレビューコメントが ${unresolvedCount} 件残っています`);
  }

  const latestByReviewer = new Map();
  for (const review of reviews) {
    const login = review.user?.login;
    if (login && (review.state === 'APPROVED' || review.state === 'CHANGES_REQUESTED')) {
      latestByReviewer.set(login.toLowerCase(), {
        state: review.state,
        commitId: typeof review.commit_id === 'string' ? review.commit_id : null,
      });
    }
  }
  const normalizedHeadSha = typeof headSha === 'string' && headSha.length > 0 ? headSha.toLowerCase() : null;
  for (const [login, entry] of latestByReviewer.entries()) {
    if (entry.state !== 'CHANGES_REQUESTED') {
      continue;
    }
    const isStaleCodeRabbitReview =
      allowStaleCodeRabbitChangesRequested &&
      unresolvedCount === 0 &&
      !hasUnauthorizedSelfResolve &&
      isCodeRabbitLogin(login) &&
      normalizedHeadSha !== null &&
      entry.commitId !== null &&
      entry.commitId.length > 0 &&
      entry.commitId.toLowerCase() !== normalizedHeadSha;
    if (!isStaleCodeRabbitReview) {
      issues.push(`レビュアー ${login} が CHANGES_REQUESTED のままです`);
    }
  }

  issues.push(...threadIssues);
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
    pr, repoOwner = null, currentMainHeadSha, ciGateCheckRun, ciGateMeta = null,
    baseTestCounts = null, nightlyLatestConclusion = null, files, filesTruncated = false,
    packageScriptsDiffs = {}, statuses = [], checkRuns = [], reviews = [],
    issueComments = [], commentsTruncated = false, reviewThreads = [], threadsTruncated = false,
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
    return { action: 'skip', shouldMerge: false, needsHuman: false, reasons: ['needs-human ラベルが付与されているため人間確認完了まで自動マージを停止しています'] };
  }
  if (pr.head?.repo === null || isForkPullRequest(pr)) {
    return { action: 'needs_human', shouldMerge: false, needsHuman: true, reasons: ['外部フォーク PR のため Fail-Closed で自動マージ対象外です'] };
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
    waitingReasons.push(`Nightly CI が失敗状態 (${nightlyLatestConclusion}) のため nightly-autofix 以外の自動マージを停止しています`);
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
      blockingReasons.push(`ci-gate メタデータの head_sha (${meta.head_sha.slice(0, 7)}) が最新コミット (${pr.head.sha.slice(0, 7)}) と不一致です`);
    } else if (meta.base_sha !== currentMainHeadSha) {
      waitingReasons.push(`ci-gate 実行時の base_sha (${meta.base_sha.slice(0, 7)}) が現在の main HEAD (${(currentMainHeadSha || '').slice(0, 7)}) と一致しません（stale base）`);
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
    headSha: pr.head.sha, files, statuses, checkRuns, reviews,
    issueComments, commentsTruncated, repoOwner, headUpdatedAtIso: pr.head_updated_at || pr.updated_at, nowMs,
  });
  const isCodeRabbitApproved = codeRabbit.state === 'approved' || codeRabbit.state === 'approved_via_local_fallback';
  if (!isCodeRabbitApproved) {
    if (codeRabbit.needsHuman) {
      needsHuman = true;
      blockingReasons.push(codeRabbit.reason);
    } else {
      waitingReasons.push(codeRabbit.reason);
    }
  }

  const threadResult = evaluateReviewThreads({
    reviews, reviewThreads, threadsTruncated, headSha: pr.head.sha,
    allowStaleCodeRabbitChangesRequested: codeRabbit.state === 'approved_via_local_fallback',
  });
  if (!threadResult.ok) {
    if (threadResult.needsHuman) {
      needsHuman = true;
      blockingReasons.push(...threadResult.reasons);
    } else {
      waitingReasons.push(...threadResult.reasons);
    }
  }

  if (needsHuman) {
    return { action: 'needs_human', shouldMerge: false, needsHuman: true, codeRabbitState: codeRabbit.state, reasons: [...blockingReasons, ...waitingReasons] };
  }
  if (waitingReasons.length > 0 || blockingReasons.length > 0) {
    return { action: 'wait', shouldMerge: false, needsHuman: false, codeRabbitState: codeRabbit.state, reasons: [...blockingReasons, ...waitingReasons] };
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
    (c) => typeof c.body === 'string' && c.body.includes(GATE_COMMENT_MARKER) && (!c.user || c.user.type === 'Bot'),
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
  token, mergeToken, owner, repo, prNumber, defaultBranch,
  currentMainHeadSha, nightlyLatestConclusion, baseTestCounts, dryRun,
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
      packageScriptsDiffs[file.filename] =
        baseScripts && headScripts ? { base: baseScripts, head: headScripts } : { fetchFailed: true };
    }
  }

  const headCommittedAt = commitRes?.commit?.committer?.date || commitRes?.commit?.author?.date || pr.updated_at;
  const decision = evaluateAutoMergeGate({
    pr: { ...pr, head_updated_at: headCommittedAt }, repoOwner: owner, currentMainHeadSha,
    ciGateCheckRun, ciGateMeta, baseTestCounts, nightlyLatestConclusion,
    files: filesRes.items, filesTruncated: filesRes.truncated, packageScriptsDiffs,
    statuses, checkRuns: checksRes.items, reviews: reviewsRes.items,
    issueComments: commentsRes.items, commentsTruncated: commentsRes.truncated,
    reviewThreads: threadsRes.threads, threadsTruncated: threadsRes.truncated,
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
    const openPrs = await fetchAllRestPages(token, `/repos/${owner}/${repo}/pulls?state=open&base=${encodeURIComponent(defaultBranch)}`);
    prNumbers = openPrs.items.filter((p) => !p.draft).map((p) => p.number);
  }

  let hadError = false;
  for (const prNumber of prNumbers) {
    try {
      const merged = await evaluateAndProcessPr({
        token, mergeToken, owner, repo, prNumber, defaultBranch, currentMainHeadSha,
        nightlyLatestConclusion, baseTestCounts: baseMeta?.tests || null, dryRun,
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

const isDirectEntry = process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;

if (isDirectEntry) {
  runCli().catch((err) => {
    process.stderr.write(`${err instanceof Error ? err.stack || err.message : String(err)}\n`);
    process.exitCode = 1;
  });
}
