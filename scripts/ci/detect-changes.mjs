import { execFileSync } from 'node:child_process';
import { appendFileSync } from 'node:fs';
import { pathToFileURL } from 'node:url';

const FULL_CI_PATTERNS = [
  /^AGENTS\.md$/,
  /^\.coderabbit\.yaml$/,
  /^\.golangci\.ya?ml$/,
  /^\.github\//,
  /^Dockerfile$/,
  /^docker-compose\.yml$/,
  /^apps\/api\/go\.(mod|sum)$/,
  /^apps\/web\/package\.json$/,
  /^apps\/web\/pnpm-lock\.yaml$/,
  /^apps\/web\/biome\.json$/,
  /^apps\/web\/\.dependency-cruiser\.cjs$/,
  /^apps\/web\/tsconfig[^/]*\.json$/,
  /^apps\/web\/vitest\.config\.[^/]+$/,
  /^apps\/web\/vite\.config\.[^/]+$/,
];

const DOCS_ONLY_PATTERNS = [
  /^docs\//,
  /^README\.md$/,
];

export function classifyChangedFiles(files, forceFull = false) {
  const result = {
    run_go: false,
    run_web: false,
    run_db: false,
    run_content: false,
    run_ci_scripts: false,
    run_full: false,
  };

  if (forceFull || !Array.isArray(files) || files.length === 0) {
    return {
      run_go: true,
      run_web: true,
      run_db: true,
      run_content: true,
      run_ci_scripts: true,
      run_full: true,
    };
  }

  for (const file of files) {
    if (FULL_CI_PATTERNS.some((re) => re.test(file))) {
      result.run_full = true;
      break;
    }
    if (file === 'api/openapi.yaml') {
      result.run_go = true;
      result.run_web = true;
      continue;
    }
    if (file.startsWith('apps/api/')) {
      result.run_go = true;
      if (file.startsWith('apps/api/internal/curriculum/')) {
        result.run_content = true;
      }
      continue;
    }
    if (file.startsWith('apps/web/')) {
      result.run_web = true;
      continue;
    }
    if (file.startsWith('db/')) {
      result.run_db = true;
      result.run_go = true;
      continue;
    }
    if (file.startsWith('content/')) {
      result.run_content = true;
      continue;
    }
    if (file.startsWith('scripts/ci/')) {
      result.run_ci_scripts = true;
      continue;
    }
    if (DOCS_ONLY_PATTERNS.some((re) => re.test(file))) {
      continue;
    }
    result.run_full = true;
    break;
  }

  if (result.run_full) {
    result.run_go = true;
    result.run_web = true;
    result.run_db = true;
    result.run_content = true;
    result.run_ci_scripts = true;
  }

  return result;
}

function runCli() {
  const eventName = process.env.GITHUB_EVENT_NAME || '';
  const fallbackBase = process.env.PR_BASE_SHA || '';
  const headSha = process.env.PR_HEAD_SHA || process.env.GITHUB_SHA || '';
  const outputPath = process.env.GITHUB_OUTPUT;

  let baseSha = fallbackBase;
  let changedFiles = [];
  let forceFull = eventName !== 'pull_request';

  if (eventName === 'pull_request') {
    try {
      baseSha = execFileSync('git', ['rev-parse', 'HEAD^1'], { encoding: 'utf8' }).trim();
    } catch {
      baseSha = fallbackBase;
    }
    try {
      const diffOut = execFileSync('git', ['diff', '--name-only', `${baseSha}..HEAD`], {
        encoding: 'utf8',
      }).trim();
      changedFiles = diffOut ? diffOut.split('\n').filter(Boolean) : [];
    } catch {
      forceFull = true;
    }
  } else {
    baseSha = headSha;
  }

  const plan = classifyChangedFiles(changedFiles, forceFull);
  const lines = [
    `base_sha=${baseSha}`,
    `head_sha=${headSha}`,
    `run_go=${plan.run_go}`,
    `run_web=${plan.run_web}`,
    `run_db=${plan.run_db}`,
    `run_content=${plan.run_content}`,
    `run_ci_scripts=${plan.run_ci_scripts}`,
    `run_full=${plan.run_full}`,
  ];

  process.stdout.write(`Changed files (${changedFiles.length}): ${changedFiles.join(', ')}\n`);
  process.stdout.write(`${lines.join('\n')}\n`);

  if (outputPath) {
    appendFileSync(outputPath, `${lines.join('\n')}\n`);
  }
}

const isDirectEntry =
  process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;

if (isDirectEntry) {
  runCli();
}
