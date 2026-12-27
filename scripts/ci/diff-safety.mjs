export const MAX_PR_FILES_HARD_LIMIT = 3000;

const PROTECTED_PATH_PATTERNS = [
  /(^|\/)AGENTS\.md$/,
  /(^|\/)CLAUDE\.md$/,
  /^\.coderabbit\.ya?ml$/,
  /(^|\/)biome\.jsonc?$/,
  /(^|\/)\.golangci\.ya?ml$/,
  /(^|\/)\.dependency-cruiser\.cjs$/,
  /(^|\/)\.gitleaks(?:ignore|\.toml)$/,
  /^\.github\//,
  /^scripts\/ci\//,
  /(^|\/)tsconfig[^/]*\.json$/,
  /(^|\/)vitest\.config\.[^/]+$/,
  /(^|\/)vite\.config\.[^/]+$/,
  /(^|\/)go\.mod$/,
  /(^|\/)arch_test\.go$/,
  /(^|\/)atlas\.hcl$/,
];

const AUTH_PIN_PATH_PATTERNS = [
  /^apps\/api\/internal\/family\/auth([^/]*)\.go$/,
  /^apps\/api\/internal\/family\/store\.go$/,
  /^apps\/api\/internal\/family\/postgres\//,
  /^apps\/web\/src\/components\/ParentGateModal\.tsx$/,
  /^apps\/(api|web\/src)\/.*(auth|parent[-_]?pin|parent[-_]?gate)/i,
];

const AUTH_PIN_DIFF_PATTERNS = [
  /\brequireFamilySession\b/,
  /\brequireParentUnlocked\b/,
  /\bhandleVerifyParentPIN\b/,
  /\bhandleLockParentPIN\b/,
  /\bhandleLogin\b/,
  /\bhandleLogout\b/,
  /\bhandleGetSession\b/,
  /\bVerifyParentPIN\b/,
  /\bLockParentSession\b/,
  /\bIsParentUnlocked\b/,
  /\bResolveSession\b/,
  /\bEnsureDevSession\b/,
  /\bSessionCookie\w*\b/,
  /\bInternalJobSecret\b/,
  /X-Internal-Job-Secret/i,
  /\bConstantTimeCompare\b/,
  /parent-pin/i,
  /\/auth\/(login|logout|session)\b/,
  /\bHashSecret\b/,
  /\bVerifySecret\b/,
];

const SUPPRESSION_PATTERNS = [
  { name: 'biome-ignore', re: /\bbiome-ignore\b/ },
  { name: '@ts-ignore', re: /@ts-ignore\b/ },
  { name: '@ts-expect-error', re: /@ts-expect-error\b/ },
  { name: '@ts-nocheck', re: /@ts-nocheck\b/ },
  { name: 'eslint-disable', re: /\beslint-disable(?:-next-line|-line)?\b/ },
  { name: '//nolint', re: /\/\/\s*nolint\b/ },
  { name: 'gitleaks:allow', re: /\bgitleaks:allow\b/i },
  { name: 'atlas:nolint', re: /\batlas:nolint\b/i },
];

const DESTRUCTIVE_SQL_PATTERNS = [
  {
    name: 'DROP statement',
    re: /\bDROP\s+(TABLE|COLUMN|INDEX|SCHEMA|VIEW|CONSTRAINT|TYPE|DATABASE|FUNCTION|TRIGGER|POLICY)\b/i,
  },
  { name: 'TRUNCATE statement', re: /\bTRUNCATE\b/i },
  { name: 'ALTER TABLE DROP', re: /\bALTER\s+TABLE\b[^;]*\bDROP\b/i },
  { name: 'ALTER COLUMN TYPE', re: /\bALTER\s+COLUMN\b[^;]*\b(?:SET\s+DATA\s+)?TYPE\b/i },
  { name: 'RENAME statement', re: /\bRENAME\s+(?:COLUMN|TO)\b/i },
  { name: 'DELETE FROM in migration', re: /\bDELETE\s+FROM\b/i },
];

const JS_SKIP_PATTERNS = [
  /\b(?:it|test|describe)\.(?:skip|only|todo|fails)\b/,
  /\b(?:it|test)\.each\s*\([^)]*\)\.(?:skip|only|todo)\b/,
  /\b(?:skipIf|runIf)\s*\(/,
  /\b(?:xit|xtest|xdescribe|fit|fdescribe)\s*\(/,
  /\bt\.skip\s*\(/,
  /\{\s*(?:skip|only|todo)\s*:\s*true\b/,
];

const GO_SKIP_PATTERNS = [
  /\b[a-zA-Z_]\w*\.Skip(?:f|Now)?\s*\(/,
  /^\s*\/\/\s*(?:go:build|\+build)\b/,
];

function isTestFilePath(filePath) {
  return (
    /_test\.go$/.test(filePath) ||
    /\.(test|spec)\.[cm]?[jt]sx?$/.test(filePath) ||
    /(^|\/)__tests__\//.test(filePath)
  );
}

function extractPatchLines(patch) {
  const added = [];
  const removed = [];
  if (typeof patch !== 'string' || patch.length === 0) {
    return { added, removed };
  }
  for (const line of patch.split('\n')) {
    if (line.startsWith('+++') || line.startsWith('---') || line.startsWith('@@')) {
      continue;
    }
    if (line.startsWith('+')) {
      added.push(line.slice(1));
    } else if (line.startsWith('-')) {
      removed.push(line.slice(1));
    }
  }
  return { added, removed };
}

function hasPackageJsonScriptsChange(patch, diffPair) {
  if (diffPair?.fetchFailed) {
    return true;
  }
  if (diffPair?.base && diffPair?.head) {
    return JSON.stringify(diffPair.base) !== JSON.stringify(diffPair.head);
  }
  if (typeof patch !== 'string') {
    return true;
  }
  let inScriptsBlock = false;
  let braceDepth = 0;
  for (const rawLine of patch.split('\n')) {
    if (rawLine.startsWith('@@')) {
      inScriptsBlock = rawLine.includes('"scripts"');
      braceDepth = inScriptsBlock ? 1 : 0;
      continue;
    }
    if (rawLine.startsWith('+++') || rawLine.startsWith('---')) {
      continue;
    }
    const isChanged = rawLine.startsWith('+') || rawLine.startsWith('-');
    const content = rawLine.slice(1);
    if (/"scripts"\s*:\s*\{/.test(content)) {
      inScriptsBlock = true;
      braceDepth = 1;
      if (isChanged) {
        return true;
      }
      if (/\}/.test(content.slice(content.indexOf('{') + 1))) {
        inScriptsBlock = false;
        braceDepth = 0;
      }
      continue;
    }
    if (inScriptsBlock) {
      if (isChanged) {
        return true;
      }
      braceDepth += (content.match(/\{/g) || []).length - (content.match(/\}/g) || []).length;
      if (braceDepth <= 0) {
        inScriptsBlock = false;
        braceDepth = 0;
      }
    }
  }
  return false;
}

function isAtlasSumTampered(file) {
  if (file.status === 'removed' || file.status === 'renamed') {
    return true;
  }
  if (file.status === 'added') {
    return false;
  }
  const { removed } = extractPatchLines(file.patch);
  return removed.some((line) => !/^h1:[A-Za-z0-9+/=]+$/.test(line.trim()));
}

export function detectProtectedFiles(files, options = {}) {
  const violations = [];
  const packageScriptsDiffs = options.packageScriptsDiffs || {};
  for (const file of files) {
    const paths = file.previous_filename ? [file.filename, file.previous_filename] : [file.filename];
    for (const candidate of paths) {
      if (PROTECTED_PATH_PATTERNS.some((re) => re.test(candidate))) {
        violations.push(`保護対象ファイルの変更: ${candidate}`);
        break;
      }
      if (/^db\/migrations\/.+\.sql$/i.test(candidate) && file.status !== 'added') {
        violations.push(`既存マイグレーションの改変/削除: ${candidate} (${file.status})`);
        break;
      }
      if (candidate === 'db/migrations/atlas.sum' && isAtlasSumTampered(file)) {
        violations.push(`atlas.sum の既存エントリ改変/削除: ${candidate} (${file.status})`);
        break;
      }
      if (/(^|\/)package\.json$/.test(candidate)) {
        if (hasPackageJsonScriptsChange(file.patch, packageScriptsDiffs[candidate])) {
          violations.push(`package.json の scripts 変更または比較失敗: ${candidate}`);
          break;
        }
      }
    }
  }
  return violations;
}

export function detectTestTampering(files, testCountComparison = null) {
  const violations = [];
  for (const file of files) {
    const isTest = isTestFilePath(file.filename) || Boolean(file.previous_filename && isTestFilePath(file.previous_filename));
    const { added, removed } = extractPatchLines(file.patch);

    if (/\.go$/.test(file.filename) && added.some((line) => /^\s*\/\/\s*(?:go:build|\+build)\b.*\bignore\b/.test(line))) {
      violations.push(`Go ビルド除外ディレクティブ追加: ${file.filename}`);
    }
    if (!isTest) {
      continue;
    }
    if (file.status === 'removed') {
      violations.push(`テストファイルの削除: ${file.filename}`);
      continue;
    }
    if (file.status === 'renamed') {
      violations.push(`テストファイルのリネーム: ${file.previous_filename} -> ${file.filename}`);
    }

    if (/\.go$/.test(file.filename)) {
      const removedTests = removed.filter((line) => /^\s*func\s+Test\w*\s*\(/.test(line)).length;
      const addedTests = added.filter((line) => /^\s*func\s+Test\w*\s*\(/.test(line)).length;
      if (removedTests > addedTests) {
        violations.push(`Go テスト関数の減少: ${file.filename} (-${removedTests} / +${addedTests})`);
      }
      if (added.some((line) => GO_SKIP_PATTERNS.some((re) => re.test(line)))) {
        violations.push(`Go テストスキップ/ビルド制約の追加: ${file.filename}`);
      }
    }

    if (/\.[cm]?[jt]sx?$/.test(file.filename)) {
      const testDeclRe = /^\s*(?:it|test)(?:\.each\s*\([^)]*\))?\s*\(/;
      const removedTests = removed.filter((line) => testDeclRe.test(line)).length;
      const addedTests = added.filter((line) => testDeclRe.test(line)).length;
      if (removedTests > addedTests) {
        violations.push(`JS/TS テスト件数の減少: ${file.filename} (-${removedTests} / +${addedTests})`);
      }
      if (added.some((line) => JS_SKIP_PATTERNS.some((re) => re.test(line)))) {
        violations.push(`JS/TS テストスキップ/限定実行の追加: ${file.filename}`);
      }
    }
  }

  if (testCountComparison?.base && testCountComparison?.head) {
    for (const suite of ['go', 'web', 'ci_gate']) {
      const baseCount = testCountComparison.base[suite];
      const headCount = testCountComparison.head[suite];
      if (typeof baseCount === 'number' && typeof headCount === 'number' && headCount < baseCount) {
        violations.push(`CI テスト件数の減少 (${suite}): ${baseCount} -> ${headCount}`);
      }
    }
  }
  return violations;
}

export function detectSuppressionDirectives(files) {
  const violations = [];
  for (const file of files) {
    if (/\.md$/i.test(file.filename)) {
      continue;
    }
    const { added } = extractPatchLines(file.patch);
    for (const line of added) {
      for (const rule of SUPPRESSION_PATTERNS) {
        if (rule.re.test(line)) {
          violations.push(`Lint/型/監査無効化ディレクティブ追加 (${rule.name}): ${file.filename}`);
        }
      }
    }
  }
  return violations;
}

export function detectDestructiveSql(files) {
  const violations = [];
  for (const file of files) {
    if (!/^db\//.test(file.filename) && !/\.sql$/i.test(file.filename)) {
      continue;
    }
    const { added } = extractPatchLines(file.patch);
    const joinedRaw = added.map((line) => line.replace(/--.*$/, '')).join('\n');
    const stripped = joinedRaw.replace(/\/\*[\s\S]*?\*\//g, ' ').replace(/\s+/g, ' ').trim();
    if (!stripped) {
      continue;
    }
    for (const rule of DESTRUCTIVE_SQL_PATTERNS) {
      if (rule.re.test(stripped)) {
        violations.push(`破壊的SQLの検出 (${rule.name}): ${file.filename}`);
      }
    }
  }
  return violations;
}

export function detectAuthPinChanges(files) {
  const violations = [];
  for (const file of files) {
    const paths = file.previous_filename ? [file.filename, file.previous_filename] : [file.filename];
    if (paths.some((p) => AUTH_PIN_PATH_PATTERNS.some((re) => re.test(p)))) {
      violations.push(`認証/親PIN領域ファイルの変更: ${file.filename}`);
      continue;
    }
    if (file.filename === 'apps/api/internal/httpapi/router.go') {
      const { added, removed } = extractPatchLines(file.patch);
      if ([...added, ...removed].some((line) => AUTH_PIN_DIFF_PATTERNS.some((re) => re.test(line)))) {
        violations.push(`認証/親PINハンドラ周辺の変更: ${file.filename}`);
      }
    }
  }
  return violations;
}

export function evaluateDiffSafety({
  files,
  expectedFileCount,
  filesTruncated = false,
  packageScriptsDiffs = {},
  testCountComparison = null,
}) {
  const violations = [];
  if (!Array.isArray(files)) {
    return ['PR差分ファイル一覧を取得できませんでした（Fail-Closed）'];
  }
  if (filesTruncated || (typeof expectedFileCount === 'number' && expectedFileCount > files.length)) {
    violations.push(
      `PR差分ファイル数がAPI取得上限を超過または欠損しています (${files.length}/${expectedFileCount ?? 'unknown'})`,
    );
  }
  if (files.length >= MAX_PR_FILES_HARD_LIMIT) {
    violations.push(`PR差分ファイル数が上限 (${MAX_PR_FILES_HARD_LIMIT}) に達しています`);
  }
  for (const file of files) {
    const hasChanges = (file.changes ?? 0) > 0 || (file.additions ?? 0) > 0 || (file.deletions ?? 0) > 0;
    if (hasChanges && (typeof file.patch !== 'string' || file.patch.length === 0)) {
      violations.push(`patch が欠損しているため自動検証不可（Fail-Closed）: ${file.filename}`);
    }
  }
  violations.push(
    ...detectProtectedFiles(files, { packageScriptsDiffs }),
    ...detectTestTampering(files, testCountComparison),
    ...detectSuppressionDirectives(files),
    ...detectDestructiveSql(files),
    ...detectAuthPinChanges(files),
  );
  return [...new Set(violations)];
}
