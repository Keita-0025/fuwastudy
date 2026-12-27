import { readdirSync, readFileSync } from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';

const SOURCE_EXTENSIONS = new Set(['.go', '.ts', '.tsx', '.js', '.jsx', '.mjs', '.cjs', '.css']);

const EXCLUDED_DIRS = new Set([
  '.git',
  'node_modules',
  'dist',
  'build',
  'coverage',
  'gen',
  'content',
  'public',
  'docs',
]);

const EXCLUDED_FILES = new Set(['pnpm-lock.yaml', 'go.sum', 'atlas.sum']);

export function findOversizedSourceFiles(rootDir, maxLines = 800) {
  const violations = [];

  function walk(currentDir) {
    for (const entry of readdirSync(currentDir, { withFileTypes: true })) {
      if (EXCLUDED_DIRS.has(entry.name)) {
        continue;
      }
      const fullPath = path.join(currentDir, entry.name);
      if (entry.isDirectory()) {
        walk(fullPath);
        continue;
      }
      if (!entry.isFile() || EXCLUDED_FILES.has(entry.name)) {
        continue;
      }
      const ext = path.extname(entry.name).toLowerCase();
      if (!SOURCE_EXTENSIONS.has(ext)) {
        continue;
      }
      const relPath = path.relative(rootDir, fullPath).split(path.sep).join('/');
      if (/(^|\/)gen\//.test(relPath) || /^content\//.test(relPath)) {
        continue;
      }
      const lineCount = readFileSync(fullPath, 'utf8').split('\n').length;
      if (lineCount > maxLines) {
        violations.push({ path: relPath, lines: lineCount, limit: maxLines });
      }
    }
  }

  walk(rootDir);
  return violations.sort((a, b) => b.lines - a.lines);
}

function runCli() {
  const rootDir = process.argv[2] || process.cwd();
  const maxLines = Number(process.env.MAX_SOURCE_LINES || '800');
  const violations = findOversizedSourceFiles(rootDir, maxLines);

  if (violations.length === 0) {
    process.stdout.write(`Source file size check passed (limit: ${maxLines} lines).\n`);
    return;
  }

  process.stderr.write(`Oversized source files detected (limit: ${maxLines} lines):\n`);
  for (const v of violations) {
    process.stderr.write(`- ${v.path}: ${v.lines} lines (limit ${v.limit})\n`);
  }
  process.exitCode = 1;
}

const isDirectEntry =
  process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href;

if (isDirectEntry) {
  runCli();
}
