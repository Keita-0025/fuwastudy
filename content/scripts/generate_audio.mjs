#!/usr/bin/env node
/**
 * FuwaStudy 事前生成音声流し込みスクリプト（VOICEVOX / ネイティブ英語TTS対応）
 * 例:
 *   node content/scripts/generate_audio.mjs --lang ja --dry-run
 *   node content/scripts/generate_audio.mjs --lang ja --voicevox-url http://127.0.0.1:50021 --speaker 3
 *   TTS_API_URL=https://api.openai.com/v1/audio/speech TTS_API_KEY=... node content/scripts/generate_audio.mjs --lang en
 */
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const contentRoot = path.resolve(__dirname, '..');
const questionsPath = path.join(contentRoot, 'questions.json');

function parseArgs(argv) {
  const args = { lang: 'all', dryRun: false, voicevoxUrl: process.env.VOICEVOX_URL || 'http://127.0.0.1:50021', speaker: Number(process.env.VOICEVOX_SPEAKER || 3) };
  for (let i = 0; i < argv.length; i++) {
    const a = argv[i];
    if (a === '--dry-run') args.dryRun = true;
    else if (a === '--lang' && argv[i + 1]) args.lang = argv[++i];
    else if (a === '--voicevox-url' && argv[i + 1]) args.voicevoxUrl = argv[++i];
    else if (a === '--speaker' && argv[i + 1]) args.speaker = Number(argv[++i]);
  }
  return args;
}

async function synthVoicevox(url, speaker, text, outPath) {
  const qRes = await fetch(`${url}/audio_query?speaker=${speaker}&text=${encodeURIComponent(text)}`, { method: 'POST' });
  if (!qRes.ok) throw new Error(`VOICEVOX audio_query failed: ${qRes.status}`);
  const query = await qRes.json();
  query.speedScale = 0.95;
  const sRes = await fetch(`${url}/synthesis?speaker=${speaker}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(query),
  });
  if (!sRes.ok) throw new Error(`VOICEVOX synthesis failed: ${sRes.status}`);
  const buf = Buffer.from(await sRes.arrayBuffer());
  fs.mkdirSync(path.dirname(outPath), { recursive: true });
  fs.writeFileSync(outPath, buf);
}

async function synthEnglishTts(text, outPath) {
  const apiUrl = process.env.TTS_API_URL;
  const apiKey = process.env.TTS_API_KEY;
  if (!apiUrl || !apiKey) {
    throw new Error('TTS_API_URL and TTS_API_KEY are required for English TTS synthesis');
  }
  const res = await fetch(apiUrl, {
    method: 'POST',
    headers: {
      Authorization: `Bearer ${apiKey}`,
      'Content-Type': 'application/json',
    },
    body: JSON.stringify({
      model: process.env.TTS_MODEL || 'tts-1-hd',
      voice: process.env.TTS_VOICE || 'nova',
      input: text,
      response_format: 'wav',
    }),
  });
  if (!res.ok) throw new Error(`English TTS failed: ${res.status}`);
  const buf = Buffer.from(await res.arrayBuffer());
  fs.mkdirSync(path.dirname(outPath), { recursive: true });
  fs.writeFileSync(outPath, buf);
}

async function main() {
  const args = parseArgs(process.argv.slice(2));
  const raw = JSON.parse(fs.readFileSync(questionsPath, 'utf8'));
  const targets = raw.questions.filter((q) => {
    if (q.audio_off || !q.audio_url) return false;
    if (args.lang === 'ja') return q.speak_lang === 'ja-JP';
    if (args.lang === 'en') return q.speak_lang === 'en-US';
    return true;
  });

  console.log(`FuwaStudy audio pipeline: ${targets.length} items (lang=${args.lang}, dryRun=${args.dryRun})`);
  for (const q of targets) {
    const rel = q.audio_url.replace(/^\/content\//, '');
    const outPath = path.join(contentRoot, rel);
    if (args.dryRun) {
      console.log(`[dry-run] ${q.speak_lang} ${rel} <= "${q.speak_text}"`);
      continue;
    }
    if (q.speak_lang === 'ja-JP') {
      await synthVoicevox(args.voicevoxUrl, args.speaker, q.speak_text, outPath);
    } else {
      await synthEnglishTts(q.speak_text, outPath);
    }
    console.log(`[ok] ${rel}`);
  }
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
