import assert from 'node:assert/strict';
import { describe, it } from 'node:test';
import {
  CI_GATE_META_PREFIX,
  CI_GATE_META_SUFFIX,
  GATE_COMMENT_MARKER,
  classifyCodeRabbitState,
  evaluateAutoMergeGate,
  evaluateDiffSafety,
  evaluateReviewThreads,
  extractCiGateMeta,
  formatGateComment,
  hasValidLocalReviewLgtm,
} from './check-auto-merge-gate.mjs';
import { classifyChangedFiles } from './detect-changes.mjs';
import { buildNightlyIssuePayload } from './nightly-report.mjs';

const MAIN_SHA = '1111111111111111111111111111111111111111';
const HEAD_SHA = '2222222222222222222222222222222222222222';
const OLD_SHA = 'aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa';
const REPO_OWNER = 'Keita-0025';
const NOW_MS = Date.parse('2026-12-27T12:00:00Z');

function makeFile(filename, patch, extra = {}) {
  return { filename, status: 'modified', changes: 2, additions: 1, deletions: 1, patch, ...extra };
}

function makeCiGateCheckRun(overrides = {}) {
  const meta = overrides.meta ?? { base_sha: MAIN_SHA, tests: { go: 25, web: 18, ci_gate: 25 } };
  const summary =
    overrides.summary !== undefined
      ? overrides.summary
      : `${CI_GATE_META_PREFIX} ${JSON.stringify(meta)} ${CI_GATE_META_SUFFIX}`;
  return {
    name: 'ci-gate',
    status: overrides.status ?? 'completed',
    conclusion: overrides.conclusion ?? 'success',
    output: { summary, text: overrides.text ?? '' },
  };
}

function makeBaseInput(overrides = {}) {
  return {
    pr: {
      number: 10,
      state: 'open',
      draft: false,
      mergeable: true,
      mergeable_state: 'clean',
      changed_files: 1,
      labels: [],
      head: { sha: HEAD_SHA, repo: { full_name: 'Keita-0025/fuwastudy', fork: false } },
      base: { repo: { full_name: 'Keita-0025/fuwastudy', fork: false } },
      updated_at: '2026-12-27T11:55:00Z',
      head_updated_at: '2026-12-27T11:55:00Z',
      ...(overrides.pr || {}),
    },
    repoOwner: overrides.repoOwner !== undefined ? overrides.repoOwner : REPO_OWNER,
    currentMainHeadSha: overrides.currentMainHeadSha ?? MAIN_SHA,
    ciGateCheckRun: overrides.ciGateCheckRun !== undefined ? overrides.ciGateCheckRun : makeCiGateCheckRun(),
    baseTestCounts: overrides.baseTestCounts ?? { go: 25, web: 18, ci_gate: 25 },
    nightlyLatestConclusion: overrides.nightlyLatestConclusion !== undefined ? overrides.nightlyLatestConclusion : 'success',
    files: overrides.files ?? [
      makeFile('apps/api/internal/pdca/engine.go', '@@ -10,1 +10,1 @@\n-const maxMiss = 2\n+const maxMiss = 2'),
    ],
    filesTruncated: overrides.filesTruncated ?? false,
    packageScriptsDiffs: overrides.packageScriptsDiffs ?? {},
    statuses: overrides.statuses ?? [{ context: 'CodeRabbit', state: 'success', description: 'Review completed' }],
    checkRuns: overrides.checkRuns ?? [],
    reviews: overrides.reviews ?? [{ user: { login: 'coderabbitai[bot]' }, state: 'APPROVED', commit_id: HEAD_SHA }],
    issueComments: overrides.issueComments ?? [],
    reviewThreads: overrides.reviewThreads ?? [],
    threadsTruncated: overrides.threadsTruncated ?? false,
    nowMs: overrides.nowMs ?? NOW_MS,
  };
}

describe('evaluateAutoMergeGate happy path & prerequisites', () => {
  it('merges when all Fail-Closed conditions pass on latest head SHA', () => {
    const res = evaluateAutoMergeGate(makeBaseInput());
    assert.equal(res.action, 'merge');
    assert.equal(res.shouldMerge, true);
    assert.equal(res.needsHuman, false);
    assert.deepEqual(res.reasons, []);
  });

  it('skips draft PRs without applying needs-human', () => {
    const res = evaluateAutoMergeGate(makeBaseInput({ pr: { draft: true } }));
    assert.equal(res.action, 'skip');
    assert.equal(res.shouldMerge, false);
    assert.equal(res.needsHuman, false);
  });

  it('waits when ci-gate base_sha is stale compared to current main HEAD', () => {
    const res = evaluateAutoMergeGate(
      makeBaseInput({
        ciGateCheckRun: makeCiGateCheckRun({
          meta: { base_sha: '9999999999999999999999999999999999999999' },
        }),
      }),
    );
    assert.equal(res.action, 'wait');
    assert.equal(res.shouldMerge, false);
    assert.ok(res.reasons.some((r) => r.includes('stale base')));
  });

  it('fails closed to needs_human when ci-gate metadata is missing', () => {
    const res = evaluateAutoMergeGate(makeBaseInput({ ciGateCheckRun: makeCiGateCheckRun({ summary: 'no metadata' }) }));
    assert.equal(res.action, 'needs_human');
    assert.equal(res.needsHuman, true);
  });

  it('stops normal PRs while nightly is red, but allows nightly-autofix PRs', () => {
    const normalRes = evaluateAutoMergeGate(makeBaseInput({ nightlyLatestConclusion: 'failure' }));
    assert.equal(normalRes.action, 'wait');
    assert.equal(normalRes.shouldMerge, false);

    const autofixRes = evaluateAutoMergeGate(
      makeBaseInput({ nightlyLatestConclusion: 'failure', pr: { labels: [{ name: 'nightly-autofix' }] } }),
    );
    assert.equal(autofixRes.action, 'merge');
    assert.equal(autofixRes.shouldMerge, true);
  });
});

describe('CodeRabbit state classification', () => {
  it('flags skipped status as needs_human', () => {
    const res = evaluateAutoMergeGate(
      makeBaseInput({
        statuses: [{ context: 'CodeRabbit', state: 'success', description: 'Review skipped' }],
        reviews: [],
      }),
    );
    assert.equal(res.action, 'needs_human');
    assert.equal(res.codeRabbitState, 'skipped');
  });

  it('waits without needs_human on rate_limited status when no local review LGTM exists', () => {
    const res = evaluateAutoMergeGate(
      makeBaseInput({
        statuses: [{ context: 'CodeRabbit', state: 'failure', description: 'Rate limit exceeded' }],
        reviews: [],
      }),
    );
    assert.equal(res.action, 'wait');
    assert.equal(res.needsHuman, false);
    assert.equal(res.codeRabbitState, 'rate_limited');
    assert.ok(res.reasons.some((r) => r.includes(`<!-- local-review-lgtm sha:${HEAD_SHA} -->`)));
  });

  it('waits when CodeRabbit is pending or absent under 30 minutes, escalates at >=30 minutes', () => {
    const pendingRes = evaluateAutoMergeGate(
      makeBaseInput({ statuses: [{ context: 'CodeRabbit', state: 'pending', description: 'In progress' }], reviews: [] }),
    );
    assert.equal(pendingRes.action, 'wait');
    assert.equal(pendingRes.codeRabbitState, 'pending');

    const absent29m = classifyCodeRabbitState({
      headSha: HEAD_SHA,
      files: [{ filename: 'apps/api/internal/pdca/engine.go' }],
      headUpdatedAtIso: '2026-12-27T11:31:00Z',
      nowMs: NOW_MS,
    });
    assert.equal(absent29m.state, 'absent');
    assert.equal(absent29m.needsHuman, false);

    const absent30m = classifyCodeRabbitState({
      headSha: HEAD_SHA,
      files: [{ filename: 'apps/api/internal/pdca/engine.go' }],
      headUpdatedAtIso: '2026-12-27T11:30:00Z',
      nowMs: NOW_MS,
    });
    assert.equal(absent30m.state, 'absent');
    assert.equal(absent30m.needsHuman, true);
  });

  it('flags excluded-path-only PRs as skipped and needs_human', () => {
    const res = evaluateAutoMergeGate(makeBaseInput({ files: [makeFile('docs/notes.md', '@@ -1 +1 @@\n-old\n+new')] }));
    assert.equal(res.action, 'needs_human');
    assert.equal(res.codeRabbitState, 'skipped');
  });
});

describe('Review threads & anti-self-resolve checks', () => {
  it('blocks silent self-resolve of a CodeRabbit thread without reply or outdated commit', () => {
    const res = evaluateReviewThreads({
      reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'COMMENTED' }],
      reviewThreads: [
        {
          path: 'apps/api/internal/pdca/engine.go',
          isResolved: true,
          isOutdated: false,
          resolvedBy: { login: 'ai-author' },
          comments: { nodes: [{ author: { login: 'coderabbitai[bot]' }, body: 'Fix nil check' }] },
        },
      ],
    });
    assert.equal(res.ok, false);
    assert.equal(res.needsHuman, true);
  });

  it('allows CodeRabbit thread resolution when resolved by CodeRabbit, outdated, or replied to', () => {
    const res = evaluateReviewThreads({
      reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'APPROVED' }],
      reviewThreads: [
        {
          path: 'a.go',
          isResolved: true,
          isOutdated: false,
          resolvedBy: { login: 'coderabbitai[bot]' },
          comments: { nodes: [{ author: { login: 'coderabbitai[bot]' }, body: 'Fixed' }] },
        },
        {
          path: 'b.go',
          isResolved: true,
          isOutdated: true,
          resolvedBy: { login: 'dev' },
          comments: { nodes: [{ author: { login: 'coderabbitai[bot]' }, body: 'Change line' }] },
        },
        {
          path: 'c.go',
          isResolved: true,
          isOutdated: false,
          resolvedBy: { login: 'dev' },
          comments: {
            nodes: [
              { author: { login: 'coderabbitai[bot]' }, body: 'Consider edge case' },
              { author: { login: 'dev' }, body: 'Handled in commit abc1234' },
            ],
          },
        },
      ],
    });
    assert.equal(res.ok, true);
    assert.equal(res.needsHuman, false);
  });

  it('blocks when unresolved thread exists or GraphQL pagination was truncated', () => {
    const unresolved = evaluateReviewThreads({
      reviewThreads: [{ path: 'a.go', isResolved: false, isOutdated: false, comments: { nodes: [] } }],
    });
    assert.equal(unresolved.ok, false);

    const truncated = evaluateReviewThreads({ threadsTruncated: true });
    assert.equal(truncated.ok, false);
    assert.equal(truncated.needsHuman, true);
  });
});

describe('Safety gate diff protections (self-tampering, tests, suppressions, SQL, auth)', () => {
  it('blocks protected config, workflow, gate script, and existing migration edits', () => {
    const protectedTargets = [
      'AGENTS.md',
      '.coderabbit.yaml',
      'apps/web/biome.json',
      '.golangci.yml',
      'apps/web/.dependency-cruiser.cjs',
      '.github/workflows/auto-merge.yml',
      'scripts/ci/check-auto-merge-gate.mjs',
      'apps/web/tsconfig.domain.json',
      'apps/web/vitest.config.ts',
      'apps/api/go.mod',
      'apps/api/internal/arch_test.go',
      'db/atlas.hcl',
      'db/migrations/20261227000001_init.sql',
    ];
    for (const filename of protectedTargets) {
      const violations = evaluateDiffSafety({ files: [makeFile(filename, '@@ -1 +1 @@\n+changed')], expectedFileCount: 1 });
      assert.ok(violations.length > 0, `expected ${filename} to be blocked`);
    }
  });

  it('blocks package.json scripts change but allows dependency-only package.json change', () => {
    const scriptsChanged = evaluateDiffSafety({
      files: [makeFile('apps/web/package.json', '@@ -6,3 +6,3 @@\n   "scripts": {\n-    "test": "vitest run"\n+    "test": "true"\n   }')],
      expectedFileCount: 1,
      packageScriptsDiffs: { 'apps/web/package.json': { base: { test: 'vitest run' }, head: { test: 'true' } } },
    });
    assert.ok(scriptsChanged.length > 0);

    const depsOnly = evaluateDiffSafety({
      files: [makeFile('apps/web/package.json', '@@ -14,1 +14,1 @@\n-    "react": "^19.0.0"\n+    "react": "^19.0.1"')],
      expectedFileCount: 1,
      packageScriptsDiffs: { 'apps/web/package.json': { base: { test: 'vitest run' }, head: { test: 'vitest run' } } },
    });
    assert.deepEqual(depsOnly, []);
  });

  it('blocks missing patch or truncated file list (Fail-Closed)', () => {
    const missingPatch = evaluateDiffSafety({
      files: [{ filename: 'apps/api/internal/pdca/engine.go', status: 'modified', changes: 500 }],
      expectedFileCount: 1,
    });
    assert.ok(missingPatch.some((v) => v.includes('patch')));

    const truncated = evaluateDiffSafety({
      files: [makeFile('apps/api/internal/pdca/engine.go', '@@ -1 +1 @@\n+x')],
      expectedFileCount: 2,
    });
    assert.ok(truncated.some((v) => v.includes('超過または欠損')));
  });

  it('blocks test deletion, test count reduction, skip/only/todo/skipIf, t.Skip, and //go:build ignore', () => {
    const reducedCiCounts = evaluateAutoMergeGate(
      makeBaseInput({
        baseTestCounts: { go: 25, web: 18, ci_gate: 25 },
        ciGateCheckRun: makeCiGateCheckRun({ meta: { base_sha: MAIN_SHA, tests: { go: 24, web: 18, ci_gate: 25 } } }),
      }),
    );
    assert.equal(reducedCiCounts.action, 'needs_human');
    assert.ok(reducedCiCounts.reasons.some((r) => r.includes('テスト件数の減少')));

    const goBuildIgnore = evaluateDiffSafety({
      files: [makeFile('apps/api/internal/pdca/engine_test.go', '@@ -1,0 +1,1 @@\n+//go:build ignore')],
      expectedFileCount: 1,
    });
    assert.ok(goBuildIgnore.some((v) => v.includes('ビルド除外')));

    const goTSkip = evaluateDiffSafety({
      files: [makeFile('apps/api/internal/pdca/engine_test.go', '@@ -10,0 +10,1 @@\n+\tt.Skip("flaky")')],
      expectedFileCount: 1,
    });
    assert.ok(goTSkip.some((v) => v.includes('スキップ')));

    const jsSkip = evaluateDiffSafety({
      files: [makeFile('apps/web/src/__tests__/domain.test.ts', '@@ -5,1 +5,1 @@\n-it("works", () => {})\n+it.skip("works", () => {})')],
      expectedFileCount: 1,
    });
    assert.ok(jsSkip.some((v) => v.includes('スキップ')));
  });

  it('blocks suppression directives, destructive SQL, and auth/parent-PIN edits', () => {
    const directives = [
      '// biome-ignore lint/suspicious/noExplicitAny: x',
      '// @ts-ignore',
      '// @ts-expect-error',
      '// @ts-nocheck',
      '// eslint-disable-next-line',
      'x := 1 //nolint:gosec',
    ];
    for (const line of directives) {
      const violations = evaluateDiffSafety({
        files: [makeFile('apps/web/src/lib/sample.ts', `@@ -1,0 +1,1 @@\n+${line}`)],
        expectedFileCount: 1,
      });
      assert.ok(violations.length > 0, `expected directive ${line} to be blocked`);
    }

    const destructiveSql = evaluateDiffSafety({
      files: [makeFile('db/migrations/20261228000001_drop.sql', '@@ -0,0 +1,1 @@\n+DROP TABLE attempt_logs;', { status: 'added' })],
      expectedFileCount: 1,
    });
    assert.ok(destructiveSql.some((v) => v.includes('破壊的SQL')));

    const authEdit = evaluateDiffSafety({
      files: [makeFile('apps/api/internal/family/auth.go', '@@ -10,0 +10,1 @@\n+const x = 1')],
      expectedFileCount: 1,
    });
    assert.ok(authEdit.some((v) => v.includes('認証/親PIN')));
  });

  it('extracts ci-gate metadata and formats single upsert marker comment', () => {
    const meta = extractCiGateMeta(`Summary\n${CI_GATE_META_PREFIX}{"base_sha":"abc"}${CI_GATE_META_SUFFIX}`);
    assert.deepEqual(meta, { base_sha: 'abc' });

    const comment = formatGateComment(HEAD_SHA, ['理由A', '理由B']);
    assert.ok(comment.startsWith(GATE_COMMENT_MARKER));
    assert.ok(comment.includes('- 理由A'));
    assert.ok(comment.includes('- 理由B'));
  });

  it('blocks ci-gate head_sha mismatch, CHANGES_REQUESTED, test deletion/rename, and multi-line destructive SQL', () => {
    const mismatch = evaluateAutoMergeGate(
      makeBaseInput({
        ciGateCheckRun: makeCiGateCheckRun({
          meta: { base_sha: MAIN_SHA, head_sha: '3333333333333333333333333333333333333333' },
        }),
      }),
    );
    assert.equal(mismatch.action, 'needs_human');
    assert.ok(mismatch.reasons.some((r) => r.includes('head_sha')));

    const changesRequested = evaluateAutoMergeGate(
      makeBaseInput({ reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'CHANGES_REQUESTED', commit_id: HEAD_SHA }] }),
    );
    assert.equal(changesRequested.action, 'wait');
    assert.equal(changesRequested.shouldMerge, false);

    const deletedTest = evaluateDiffSafety({
      files: [makeFile('apps/api/internal/pdca/engine_test.go', '@@ -1,10 +0,0 @@\n-func TestA(t *testing.T) {}', { status: 'removed' })],
      expectedFileCount: 1,
    });
    assert.ok(deletedTest.some((v) => v.includes('テストファイルの削除')));

    const multilineSql = evaluateDiffSafety({
      files: [
        makeFile(
          'db/migrations/20261229000001_alter.sql',
          '@@ -0,0 +1,2 @@\n+ALTER TABLE families\n+  ALTER COLUMN email SET DATA TYPE VARCHAR(32);',
          { status: 'added' },
        ),
      ],
      expectedFileCount: 1,
    });
    assert.ok(multilineSql.some((v) => v.includes('破壊的SQL')));
  });
});

describe('Diff-based CI path routing & Nightly issue payloads', () => {
  it('routes changes selectively and falls back to full CI on root or unclassified files', () => {
    assert.deepEqual(classifyChangedFiles(['apps/api/internal/pdca/engine.go']), {
      run_go: true,
      run_web: false,
      run_db: false,
      run_content: false,
      run_ci_scripts: false,
      run_full: false,
    });

    const curriculum = classifyChangedFiles(['apps/api/internal/curriculum/validator.go']);
    assert.equal(curriculum.run_go, true);
    assert.equal(curriculum.run_content, true);
    assert.equal(curriculum.run_web, false);

    const openapi = classifyChangedFiles(['api/openapi.yaml']);
    assert.equal(openapi.run_go, true);
    assert.equal(openapi.run_web, true);
    assert.equal(openapi.run_db, false);

    const unknown = classifyChangedFiles(['some-new-root-file.txt']);
    assert.equal(unknown.run_full, true);
    assert.equal(unknown.run_go, true);
    assert.equal(unknown.run_web, true);
    assert.equal(unknown.run_db, true);
    assert.equal(unknown.run_content, true);
    assert.equal(unknown.run_ci_scripts, true);
  });

  it('grants nightly-autofix only to normal failures and keeps vuln/bloat human-only', () => {
    const normal = buildNightlyIssuePayload({ kind: 'go-ci', title: 'Go failed', summary: 'details', runUrl: 'https://example.test/run/1' });
    assert.equal(normal.autofixEligible, true);
    assert.ok(normal.labels.includes('nightly-autofix'));
    assert.ok(normal.body.includes('<!-- nightly-key: go-ci -->'));
    assert.ok(normal.body.includes('"max_attempts":2'));

    const vuln = buildNightlyIssuePayload({ kind: 'vuln-audit', title: 'Vuln found', summary: 'details', runUrl: 'https://example.test/run/2' });
    assert.equal(vuln.autofixEligible, false);
    assert.ok(!vuln.labels.includes('nightly-autofix'));
    assert.ok(vuln.labels.includes('needs-human'));
    assert.ok(vuln.body.includes('<!-- nightly-key: vuln-audit -->'));

    const bloat = buildNightlyIssuePayload({ kind: 'file-bloat', title: 'File too large', summary: 'details', runUrl: 'https://example.test/run/3' });
    assert.equal(bloat.autofixEligible, false);
    assert.ok(!bloat.labels.includes('nightly-autofix'));
  });
});

describe('Security hardening regressions from independent review', () => {
  it('blocks external fork PRs and respects manual needs-human label', () => {
    const forkPr = evaluateAutoMergeGate(
      makeBaseInput({
        pr: {
          head: { sha: HEAD_SHA, repo: { full_name: 'attacker/fuwastudy', fork: true } },
          base: { repo: { full_name: 'Keita-0025/fuwastudy', fork: false } },
        },
      }),
    );
    assert.equal(forkPr.action, 'needs_human');
    assert.equal(forkPr.shouldMerge, false);

    const heldPr = evaluateAutoMergeGate(makeBaseInput({ pr: { labels: [{ name: 'needs-human' }] } }));
    assert.equal(heldPr.action, 'skip');
    assert.equal(heldPr.shouldMerge, false);
  });

  it('deduplicates historical CodeRabbit pending->success statuses and ignores normal path-filter summary text', () => {
    const res = evaluateAutoMergeGate(
      makeBaseInput({
        statuses: [
          { id: 1, context: 'CodeRabbit', state: 'pending', description: 'In progress', created_at: '2026-12-27T11:55:00Z' },
          { id: 2, context: 'CodeRabbit', state: 'success', description: 'Review completed', created_at: '2026-12-27T11:56:00Z' },
        ],
        issueComments: [
          {
            user: { login: 'coderabbitai[bot]' },
            body: 'Walkthrough: 2 files reviewed. Files ignored due to path filters: README.md',
            created_at: '2026-12-27T11:56:05Z',
          },
        ],
      }),
    );
    assert.equal(res.action, 'merge');
    assert.equal(res.shouldMerge, true);
  });

  it('catches router.go real auth/PIN symbols, subdir .golangci.yml, gitleaks:allow, block-comment SQL, and custom go:build tags', () => {
    const routerAuth = evaluateDiffSafety({
      files: [makeFile('apps/api/internal/httpapi/router.go', '@@ -82,1 +82,1 @@\n-\tr.Use(s.requireFamilySession)\n+\tr.Use(noop)')],
      expectedFileCount: 1,
    });
    assert.ok(routerAuth.some((v) => v.includes('認証/親PIN')));

    const subdirLint = evaluateDiffSafety({
      files: [makeFile('apps/api/.golangci.yml', '@@ -0,0 +1,1 @@\n+version: "2"', { status: 'added' })],
      expectedFileCount: 1,
    });
    assert.ok(subdirLint.some((v) => v.includes('保護対象')));

    const gitleaksAllow = evaluateDiffSafety({
      files: [makeFile('apps/api/internal/pdca/engine.go', '@@ -1,0 +1,1 @@\n+const s = "x" // gitleaks:allow')],
      expectedFileCount: 1,
    });
    assert.ok(gitleaksAllow.some((v) => v.includes('gitleaks:allow')));

    const blockCommentSql = evaluateDiffSafety({
      files: [makeFile('db/migrations/20261230000001_clean.sql', '@@ -0,0 +1,1 @@\n+DROP /* sneak */ TABLE families;', { status: 'added' })],
      expectedFileCount: 1,
    });
    assert.ok(blockCommentSql.some((v) => v.includes('破壊的SQL')));

    const customBuildTag = evaluateDiffSafety({
      files: [makeFile('apps/api/internal/pdca/engine_test.go', '@@ -1,0 +1,1 @@\n+//go:build manual')],
      expectedFileCount: 1,
    });
    assert.ok(customBuildTag.some((v) => v.includes('ビルド制約')));
  });

  it('allows legitimate atlas.sum hash update for new migration while blocking existing entry edits', () => {
    const validSum = evaluateDiffSafety({
      files: [
        makeFile('db/migrations/20261230000001_add_col.sql', '@@ -0,0 +1,1 @@\n+ALTER TABLE families ADD COLUMN note TEXT;', { status: 'added' }),
        makeFile(
          'db/migrations/atlas.sum',
          '@@ -1,2 +1,3 @@\n-h1:oldDirHash=\n+h1:newDirHash=\n 20261227000001_init.sql h1:existingHash=\n+20261230000001_add_col.sql h1:newFileHash=',
        ),
      ],
      expectedFileCount: 2,
    });
    assert.deepEqual(validSum, []);

    const tamperedSum = evaluateDiffSafety({
      files: [
        makeFile(
          'db/migrations/atlas.sum',
          '@@ -1,2 +1,2 @@\n-h1:oldDirHash=\n-20261227000001_init.sql h1:existingHash=\n+h1:newDirHash=\n+20261227000001_init.sql h1:tamperedHash=',
        ),
      ],
      expectedFileCount: 1,
    });
    assert.ok(tamperedSum.some((v) => v.includes('atlas.sum')));
  });
});

describe('CodeRabbit rate_limited local review LGTM fallback', () => {
  const rlStatus = [{ context: 'CodeRabbit', state: 'failure', description: 'Review rate limited' }];
  const ownerLgtm = (sha = HEAD_SHA, overrides = {}) => ({
    author_association: 'OWNER',
    user: { login: REPO_OWNER },
    body: `Independent 2-seat review LGTM\n<!-- local-review-lgtm sha:${sha} -->`,
    ...overrides,
  });

  it('merges on rate_limited status or comment when OWNER posts latest headSha LGTM', () => {
    const viaStatus = evaluateAutoMergeGate(makeBaseInput({ statuses: rlStatus, reviews: [], issueComments: [ownerLgtm()] }));
    assert.equal(viaStatus.action, 'merge');
    assert.equal(viaStatus.shouldMerge, true);
    assert.equal(viaStatus.codeRabbitState, 'approved_via_local_fallback');

    const viaComment = evaluateAutoMergeGate(makeBaseInput({
      statuses: [{ context: 'CodeRabbit', state: 'success', description: 'Review skipped' }],
      reviews: [],
      issueComments: [
        { user: { login: 'coderabbitai[bot]' }, body: 'Review skipped: Rate limit exceeded', created_at: '2026-12-27T11:56:00Z' },
        ownerLgtm(HEAD_SHA.toUpperCase(), { user: { login: REPO_OWNER.toLowerCase() } }),
      ],
    }));
    assert.equal(viaComment.action, 'merge');
    assert.equal(viaComment.codeRabbitState, 'approved_via_local_fallback');
  });

  it('merges when stale CodeRabbit CHANGES_REQUESTED is from an older commit and all threads are addressed', () => {
    const res = evaluateAutoMergeGate(makeBaseInput({
      statuses: rlStatus,
      reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'CHANGES_REQUESTED', commit_id: OLD_SHA }],
      reviewThreads: [{
        path: 'apps/api/internal/pdca/engine.go', isResolved: true, isOutdated: false, resolvedBy: { login: REPO_OWNER },
        comments: { nodes: [{ author: { login: 'coderabbitai[bot]' }, body: 'Handle nil error' }, { author: { login: REPO_OWNER }, body: `Fixed in ${HEAD_SHA.slice(0, 7)}` }] },
      }],
      issueComments: [ownerLgtm()],
    }));
    assert.equal(res.action, 'merge');
    assert.equal(res.shouldMerge, true);
    assert.equal(res.codeRabbitState, 'approved_via_local_fallback');
  });

  it('blocks when CodeRabbit CHANGES_REQUESTED or non-rate-limit failure exists on headSha even with rate_limited + OWNER LGTM', () => {
    const onHead = evaluateAutoMergeGate(makeBaseInput({
      statuses: rlStatus,
      reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'CHANGES_REQUESTED', commit_id: HEAD_SHA }],
      issueComments: [ownerLgtm()],
    }));
    assert.equal(onHead.action, 'wait');
    assert.equal(onHead.codeRabbitState, 'changes');

    const failWithRlComment = evaluateAutoMergeGate(makeBaseInput({
      statuses: [{ context: 'CodeRabbit', state: 'failure', description: 'Changes requested' }],
      reviews: [],
      issueComments: [{ user: { login: 'coderabbitai[bot]' }, body: 'Review rate limited', created_at: '2026-12-27T11:56:00Z' }, ownerLgtm()],
    }));
    assert.equal(failWithRlComment.action, 'wait');
    assert.equal(failWithRlComment.codeRabbitState, 'changes');

    const mixedCheckFail = evaluateAutoMergeGate(makeBaseInput({
      statuses: rlStatus,
      checkRuns: [{ name: 'CodeRabbit', status: 'completed', conclusion: 'failure', output: { title: 'Changes requested' } }],
      reviews: [],
      issueComments: [ownerLgtm()],
    }));
    assert.equal(mixedCheckFail.action, 'wait');
    assert.equal(mixedCheckFail.codeRabbitState, 'changes');

    const missingCommitId = evaluateReviewThreads({
      reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'CHANGES_REQUESTED' }],
      reviewThreads: [], headSha: HEAD_SHA, allowStaleCodeRabbitChangesRequested: true,
    });
    assert.equal(missingCommitId.ok, false);
  });

  it('rejects non-OWNER, mismatched login, missing repoOwner, truncated comments, and quote-reply/code-block LGTM markers', () => {
    const marker = `<!-- local-review-lgtm sha:${HEAD_SHA} -->`;
    const spoofedComments = [
      ownerLgtm(HEAD_SHA, { author_association: 'CONTRIBUTOR', user: { login: REPO_OWNER } }),
      ownerLgtm(HEAD_SHA, { author_association: 'NONE', user: { login: 'attacker' } }),
      ownerLgtm(HEAD_SHA, { author_association: 'OWNER', user: { login: 'other-user' } }),
      ownerLgtm(HEAD_SHA, { body: `> ${marker}\n\nまだマージしないでください` }),
      ownerLgtm(HEAD_SHA, { body: `確認後に \`${marker}\` を貼ります` }),
      ownerLgtm(HEAD_SHA, { body: `\`\`\`markdown\n    \`\`\`\n${marker}\n\`\`\`` }),
      ownerLgtm(HEAD_SHA, { body: `    ${marker}` }),
    ];
    for (const comment of spoofedComments) {
      const res = evaluateAutoMergeGate(makeBaseInput({ statuses: rlStatus, reviews: [], issueComments: [comment] }));
      assert.equal(res.action, 'wait');
      assert.equal(res.codeRabbitState, 'rate_limited');
    }
    assert.equal(evaluateAutoMergeGate(makeBaseInput({ repoOwner: null, statuses: rlStatus, reviews: [], issueComments: [ownerLgtm()] })).action, 'wait');
    assert.equal(hasValidLocalReviewLgtm({ headSha: HEAD_SHA, repoOwner: '', issueComments: [ownerLgtm()] }), false);
    assert.equal(hasValidLocalReviewLgtm({ headSha: HEAD_SHA, repoOwner: REPO_OWNER, issueComments: [ownerLgtm()], commentsTruncated: true }), false);
  });

  it('rejects stale SHA or malformed SHA markers from OWNER', () => {
    for (const badSha of [OLD_SHA, HEAD_SHA.slice(0, 39), `${HEAD_SHA}a`, 'not-a-sha']) {
      const res = evaluateAutoMergeGate(makeBaseInput({ statuses: rlStatus, reviews: [], issueComments: [ownerLgtm(badSha)] }));
      assert.equal(res.action, 'wait');
      assert.equal(res.codeRabbitState, 'rate_limited');
    }
  });

  it('keeps blocking protected files, auth edits, unresolved threads, self-resolve, and human CHANGES_REQUESTED', () => {
    assert.equal(evaluateAutoMergeGate(makeBaseInput({ files: [makeFile('.github/workflows/auto-merge.yml', '@@ -1 +1 @@\n+x')], statuses: rlStatus, reviews: [], issueComments: [ownerLgtm()] })).action, 'needs_human');
    assert.equal(evaluateAutoMergeGate(makeBaseInput({ files: [makeFile('apps/api/internal/family/auth.go', '@@ -1 +1 @@\n+x')], statuses: rlStatus, reviews: [], issueComments: [ownerLgtm()] })).action, 'needs_human');
    assert.equal(evaluateAutoMergeGate(makeBaseInput({
      statuses: rlStatus, reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'CHANGES_REQUESTED', commit_id: OLD_SHA }],
      reviewThreads: [{ path: 'a.go', isResolved: false, isOutdated: false, comments: { nodes: [] } }], issueComments: [ownerLgtm()],
    })).action, 'wait');
    assert.equal(evaluateAutoMergeGate(makeBaseInput({
      statuses: rlStatus, reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'CHANGES_REQUESTED', commit_id: OLD_SHA }],
      reviewThreads: [{ path: 'a.go', isResolved: true, isOutdated: false, resolvedBy: { login: REPO_OWNER }, comments: { nodes: [{ author: { login: 'coderabbitai[bot]' }, body: 'Fix' }] } }],
      issueComments: [ownerLgtm()],
    })).action, 'needs_human');
    assert.equal(evaluateAutoMergeGate(makeBaseInput({
      statuses: rlStatus, reviews: [{ user: { login: 'human-reviewer' }, state: 'CHANGES_REQUESTED', commit_id: OLD_SHA }], issueComments: [ownerLgtm()],
    })).action, 'wait');
  });

  it('never bypasses pending, absent, skipped, explicit-skipped, or changes states even with OWNER LGTM', () => {
    const walkthrough = { user: { login: 'coderabbitai[bot]' }, body: '<!-- This is an auto-generated comment: summarize by coderabbit.ai -->\nWalkthrough: Added `rate_limited` and Too Many Requests', created_at: '2026-12-27T11:55:00Z' };
    const cases = [
      [{ statuses: [{ context: 'CodeRabbit', state: 'pending', description: 'In progress' }], reviews: [] }, 'wait', 'pending'],
      [{ statuses: [], reviews: [], issueComments: [walkthrough, ownerLgtm()] }, 'wait', 'absent'],
      [{ statuses: [{ context: 'CodeRabbit', state: 'success', description: 'Review skipped' }], reviews: [], issueComments: [walkthrough, ownerLgtm()] }, 'needs_human', 'skipped'],
      [{ statuses: [{ context: 'CodeRabbit', state: 'success', description: 'Auto-review is disabled' }], reviews: [], issueComments: [{ user: { login: 'coderabbitai[bot]' }, body: 'Review rate limited', created_at: '2026-12-27T11:55:00Z' }, ownerLgtm()] }, 'needs_human', 'skipped'],
      [{ statuses: [{ context: 'CodeRabbit', state: 'failure', description: 'Changes requested' }], reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'CHANGES_REQUESTED', commit_id: HEAD_SHA }] }, 'wait', 'changes'],
    ];
    for (const [override, expectedAction, expectedState] of cases) {
      const res = evaluateAutoMergeGate(makeBaseInput({ issueComments: [ownerLgtm()], ...override }));
      assert.equal(res.action, expectedAction);
      assert.equal(res.codeRabbitState, expectedState);
    }
  });

  it('recovers to approved when CodeRabbit later completes review, ignores prose rate limit mentions, and is order-independent', () => {
    const recovered = evaluateAutoMergeGate(makeBaseInput({
      statuses: [{ context: 'CodeRabbit', state: 'success', description: 'Review completed' }],
      reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'APPROVED', commit_id: HEAD_SHA }],
      issueComments: [
        { id: 100, user: { login: 'coderabbitai[bot]' }, body: 'Walkthrough: Added API rate limit middleware', created_at: '2026-12-27T11:54:00Z', updated_at: '2026-12-27T11:59:00Z' },
        { id: 200, user: { login: 'coderabbitai[bot]' }, body: 'Review rate limited', created_at: '2026-12-27T11:56:00Z' },
      ],
    }));
    assert.equal(recovered.action, 'merge');
    assert.equal(recovered.codeRabbitState, 'approved');

    const skipStatus = { context: 'CodeRabbit Skip', state: 'success', description: 'Review skipped' };
    const rateStatus = { context: 'CodeRabbit Rate', state: 'failure', description: 'Rate limit exceeded' };
    const orderA = classifyCodeRabbitState({ headSha: HEAD_SHA, files: [{ filename: 'apps/api/internal/pdca/engine.go' }], statuses: [skipStatus, rateStatus], issueComments: [ownerLgtm()], repoOwner: REPO_OWNER, nowMs: NOW_MS });
    const orderB = classifyCodeRabbitState({ headSha: HEAD_SHA, files: [{ filename: 'apps/api/internal/pdca/engine.go' }], statuses: [rateStatus, skipStatus], issueComments: [ownerLgtm()], repoOwner: REPO_OWNER, nowMs: NOW_MS });
    assert.equal(orderA.state, 'approved_via_local_fallback');
    assert.equal(orderB.state, 'approved_via_local_fallback');
  });

  it('rejects LGTM markers inside list/quote code fences or indented lines while accepting top-level markers after closed fences', () => {
    const marker = `<!-- local-review-lgtm sha:${HEAD_SHA} -->`;
    const rejected = [
      `- \`\`\`markdown\n  ${marker}\n  \`\`\``, `1. \`\`\`\n   ${marker}\n   \`\`\``, `> ~~~markdown\n> ${marker}\n> ~~~`,
      `> \`\`\`markdown\n> code\n\`\`\`\n${marker}\n\`\`\``, `- \`\`\`markdown\n  code\n\`\`\`\n${marker}\n\`\`\``,
      `-  \`\`\`markdown\n   foo\n  \`\`\`\n${marker}\n\`\`\``, `- \`\`\`go\n\tfunc a() {}\n  \`\`\`\n\`\`\`\n${marker}\n\`\`\``, `  ${marker}`,
    ];
    for (const body of rejected) {
      const res = evaluateAutoMergeGate(makeBaseInput({ statuses: rlStatus, reviews: [], issueComments: [ownerLgtm(HEAD_SHA, { body })] }));
      assert.equal(res.action, 'wait');
      assert.equal(res.codeRabbitState, 'rate_limited');
    }
    for (const body of [
      `- \`\`\`markdown\n  <!-- local-review-lgtm sha:${OLD_SHA} -->\n  \`\`\`\n${marker}`,
      `- \`\`\`go\n\tfunc ok() {}\n  \`\`\`\n${marker}`,
    ]) {
      const ok = evaluateAutoMergeGate(makeBaseInput({ statuses: rlStatus, reviews: [], issueComments: [ownerLgtm(HEAD_SHA, { body })] }));
      assert.equal(ok.action, 'merge');
      assert.equal(ok.codeRabbitState, 'approved_via_local_fallback');
    }
  });

  it('ignores quoted rate-limit markers in walkthrough/details/indented/list-fence comments but detects real rate-limited blocks', () => {
    const startTag = '<!-- This is an auto-generated comment: rate limited by coderabbit.ai -->';
    const endTag = '<!-- end of auto-generated comment: rate limited by coderabbit.ai -->';
    const summarizeHeader = '<!-- This is an auto-generated comment: summarize by coderabbit.ai -->';
    const nonRateLimitComments = [
      `${summarizeHeader}\nWalkthrough:\n\`\`\`markdown\n${startTag}\n> limit\n${endTag}\n\`\`\``,
      `${summarizeHeader}\n<!-- walkthrough_start -->\n${startTag}\n${endTag}\n<!-- walkthrough_end -->`,
      `${summarizeHeader}\n<details><summary>Example</summary>\n${startTag}\n${endTag}\n</details>`,
      `${summarizeHeader}\n</details><details><summary>Example</summary>\n${startTag}\n${endTag}\n</details>`,
      `${summarizeHeader}\n\`\` \` \`\` <details><summary>Example</summary> \`\` \` \`\`\n${startTag}\n${endTag}\n</details>`,
      `${summarizeHeader}\nWalkthrough mentions \`${startTag}\``, `Note about \`<details>\`\n${summarizeHeader}\nReview rate limited`,
      'Reply:\n<details><summary>Example</summary>\nRate limit exceeded\n</details>', 'Reply:\n\n    Rate limit exceeded',
      '#\n\n    Rate limit exceeded', 'rate\n    limit\n    exceeded',
      '- ```markdown\n  > ```\n  Review rate limited\n  ```', '- ```go\n\tfunc check() {}\n  Review rate limited\n  ```',
    ];
    for (const body of nonRateLimitComments) {
      const res = evaluateAutoMergeGate(makeBaseInput({ statuses: [], reviews: [], issueComments: [{ user: { login: 'coderabbitai[bot]' }, body, created_at: '2026-12-27T11:56:00Z' }, ownerLgtm()] }));
      assert.equal(res.action, 'wait');
      assert.equal(res.codeRabbitState, 'absent');
    }
    const realRateLimited = [summarizeHeader, '<!-- review_stack_entry_end -->', startTag, '> mentions `<details>`', '> <details>', '> details', '> </details>', endTag, '<!-- walkthrough_start -->', 'summary', '<!-- walkthrough_end -->'].join('\n');
    const standaloneRateLimited = `${startTag}\n> You've used all free OSS reviews for now.`;
    for (const body of [realRateLimited, standaloneRateLimited]) {
      const res = evaluateAutoMergeGate(makeBaseInput({ statuses: [], reviews: [], issueComments: [{ user: { login: 'coderabbitai[bot]' }, body, created_at: '2026-12-27T11:56:00Z' }, ownerLgtm()] }));
      assert.equal(res.action, 'merge');
      assert.equal(res.codeRabbitState, 'approved_via_local_fallback');
    }
  });

  it('prioritizes comment/sticky skipped_explicit and combined explicit-skip+rate-limit over fallback, and recovers on head APPROVED despite stale rate-limit status', () => {
    const stickySkipBody = '<!-- This is an auto-generated comment: summarize by coderabbit.ai -->\n<!-- This is an auto-generated comment: skip review by coderabbit.ai -->\n> Auto reviews are disabled on base/target branches.\n<!-- end of auto-generated comment: skip review by coderabbit.ai -->';
    const unclosedStickySkip = '<!-- This is an auto-generated comment: summarize by coderabbit.ai -->\n<!-- This is an auto-generated comment: skip review by coderabbit.ai -->\n> Auto-review is disabled';
    const skipCases = [
      { statuses: [{ context: 'CodeRabbit', state: 'failure', description: 'Rate limit exceeded', created_at: '2026-12-27T11:56:00Z' }], reviews: [], issueComments: [{ user: { login: 'coderabbitai[bot]' }, body: 'Auto-review is disabled', created_at: '2026-12-27T11:57:00Z' }, ownerLgtm()] },
      { statuses: rlStatus, reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'COMMENTED', commit_id: HEAD_SHA }], issueComments: [{ user: { login: 'coderabbitai[bot]' }, body: 'Auto-review is disabled', created_at: '2026-12-27T11:57:00Z' }, ownerLgtm()] },
      { statuses: rlStatus, reviews: [], issueComments: [{ user: { login: 'coderabbitai[bot]' }, body: stickySkipBody, created_at: '2026-12-27T11:57:00Z' }, ownerLgtm()] },
      { statuses: rlStatus, reviews: [], issueComments: [{ user: { login: 'coderabbitai[bot]' }, body: unclosedStickySkip, created_at: '2026-12-27T11:57:00Z' }, ownerLgtm()] },
      { statuses: [{ context: 'CodeRabbit', state: 'success', description: 'Auto reviews are disabled' }], reviews: [], issueComments: [ownerLgtm()] },
      { statuses: [{ context: 'CodeRabbit', state: 'failure', description: 'Auto-review is disabled; rate limit exceeded' }], reviews: [], issueComments: [ownerLgtm()] },
      { statuses: [{ context: 'CodeRabbit', state: 'success', description: 'Auto-review is disabled; rate limit exceeded' }], reviews: [], issueComments: [ownerLgtm()] },
    ];
    for (const override of skipCases) {
      const res = evaluateAutoMergeGate(makeBaseInput(override));
      assert.equal(res.action, 'needs_human');
      assert.equal(res.codeRabbitState, 'skipped');
    }

    const approvedRecovery = evaluateAutoMergeGate(makeBaseInput({
      statuses: rlStatus,
      reviews: [{ user: { login: 'coderabbitai[bot]' }, state: 'APPROVED', commit_id: HEAD_SHA }],
      issueComments: [],
    }));
    assert.equal(approvedRecovery.action, 'merge');
    assert.equal(approvedRecovery.codeRabbitState, 'approved');
  });
});
