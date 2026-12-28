#!/usr/bin/env node
import { execFileSync } from 'node:child_process';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const __dirname = path.dirname(fileURLToPath(import.meta.url));
const contentRoot = path.resolve(__dirname, '..');
const repoRoot = path.resolve(contentRoot, '..');
const apiDir = path.join(repoRoot, 'apps', 'api');
const audioRoot = path.join(contentRoot, 'audio');
const manifestPath = path.join(audioRoot, 'manifest.json');
const FETCH_TIMEOUT_MS = 60_000;
const HEX_KEY_RE = /^[0-9a-f]{16}$/;

const VOICE_CATALOG = {
  hau: { id: 'hau', lang: 'ja-JP', provider: 'voicevox', speaker: 10 },
  tsumugi: { id: 'tsumugi', lang: 'ja-JP', provider: 'voicevox', speaker: 8 },
  metan: { id: 'metan', lang: 'ja-JP', provider: 'voicevox', speaker: 2 },
  zundamon: { id: 'zundamon', lang: 'ja-JP', provider: 'voicevox', speaker: 3 },
  woman_clear: {
    id: 'woman_clear',
    lang: 'ja-JP',
    provider: 'gcp_tts',
    languageCode: 'ja-JP',
    voiceName: 'ja-JP-Neural2-B',
  },
  en_leda: {
    id: 'en_leda',
    lang: 'en-US',
    provider: 'gcp_tts',
    languageCode: 'en-US',
    voiceName: 'en-US-Chirp3-HD-Leda',
  },
  en_clear: {
    id: 'en_clear',
    lang: 'en-US',
    provider: 'gcp_tts',
    languageCode: 'en-US',
    voiceName: 'en-US-Neural2-F',
  },
};

const ALL_VOICE_IDS = Object.keys(VOICE_CATALOG);

function requireFlagValue(argv, index, flag) {
  const next = argv[index + 1];
  if (!next || next.startsWith('--')) {
    throw new Error(`Missing value for ${flag}`);
  }
  return next;
}

function parseArgs(argv) {
  const args = {
    phrasesJson: '',
    voices: [...ALL_VOICE_IDS],
    voicevoxUrl: (process.env.VOICEVOX_URL || 'http://127.0.0.1:50021').replace(/\/+$/, ''),
    gcpProject: (process.env.GCP_PROJECT || '').trim(),
    dryRun: false,
    skipExisting: false,
    manifestOnly: false,
  };

  for (let i = 0; i < argv.length; i += 1) {
    const a = argv[i];
    if (a === '--dry-run') {
      args.dryRun = true;
    } else if (a === '--skip-existing') {
      args.skipExisting = true;
    } else if (a === '--manifest-only') {
      args.manifestOnly = true;
    } else if (a === '--phrases-json') {
      args.phrasesJson = requireFlagValue(argv, i, a);
      i += 1;
    } else if (a === '--voices') {
      const raw = requireFlagValue(argv, i, a);
      i += 1;
      args.voices = [
        ...new Set(
          raw
            .split(',')
            .map((v) => v.trim())
            .filter(Boolean),
        ),
      ];
    } else if (a === '--voicevox-url') {
      args.voicevoxUrl = requireFlagValue(argv, i, a).replace(/\/+$/, '');
      i += 1;
    } else if (a === '--gcp-project') {
      args.gcpProject = requireFlagValue(argv, i, a).trim();
      i += 1;
    } else {
      throw new Error(`Unknown argument: ${a}`);
    }
  }

  if (args.voices.length === 0) {
    throw new Error(`--voices must contain at least one voice id. Allowed: ${ALL_VOICE_IDS.join(', ')}`);
  }
  for (const v of args.voices) {
    if (!Object.hasOwn(VOICE_CATALOG, v)) {
      throw new Error(`Unknown voice id "${v}". Allowed: ${ALL_VOICE_IDS.join(', ')}`);
    }
  }
  return args;
}

function resolveGcpProject(explicitProject) {
  if (explicitProject) {
    return explicitProject;
  }
  try {
    const configured = execFileSync('gcloud', ['config', 'get-value', 'project'], {
      encoding: 'utf8',
    }).trim();
    if (configured && configured !== '(unset)') {
      return configured;
    }
  } catch {
    // Fall through to explicit error below.
  }
  throw new Error('GCP project is required for Google Cloud TTS voices (pass --gcp-project or set GCP_PROJECT)');
}

function loadPhrases(phrasesJsonPath) {
  let rawText;
  if (phrasesJsonPath) {
    rawText = fs.readFileSync(path.resolve(phrasesJsonPath), 'utf8');
  } else {
    rawText = execFileSync('go', ['run', './cmd/audiophrases', '-content-dir', contentRoot], {
      cwd: apiDir,
      encoding: 'utf8',
      maxBuffer: 16 * 1024 * 1024,
    });
  }
  const parsed = JSON.parse(rawText);
  if (!parsed || !Array.isArray(parsed.phrases)) {
    throw new Error('Invalid phrases JSON payload: expected { phrases: [...] }');
  }
  for (const phrase of parsed.phrases) {
    if (!phrase || typeof phrase.key !== 'string' || !HEX_KEY_RE.test(phrase.key)) {
      throw new Error(`Invalid phrase key in phrases JSON: ${JSON.stringify(phrase?.key)}`);
    }
  }
  return parsed.phrases;
}

function getGcpAccessToken() {
  if (process.env.GCP_ACCESS_TOKEN) {
    return process.env.GCP_ACCESS_TOKEN.trim();
  }
  return execFileSync('gcloud', ['auth', 'print-access-token'], { encoding: 'utf8' }).trim();
}

async function synthVoicevoxWav(baseUrl, speaker, text) {
  const queryUrl = `${baseUrl}/audio_query?speaker=${speaker}&text=${encodeURIComponent(text)}`;
  const qRes = await fetch(queryUrl, {
    method: 'POST',
    signal: AbortSignal.timeout(FETCH_TIMEOUT_MS),
  });
  if (!qRes.ok) {
    throw new Error(`VOICEVOX audio_query failed (${qRes.status}): ${await qRes.text()}`);
  }
  const query = await qRes.json();
  query.speedScale = 0.96;
  const sRes = await fetch(`${baseUrl}/synthesis?speaker=${speaker}`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(query),
    signal: AbortSignal.timeout(FETCH_TIMEOUT_MS),
  });
  if (!sRes.ok) {
    throw new Error(`VOICEVOX synthesis failed (${sRes.status}): ${await sRes.text()}`);
  }
  return Buffer.from(await sRes.arrayBuffer());
}

async function requestGcpTts(accessToken, gcpProject, voiceCfg, text) {
  return fetch('https://texttospeech.googleapis.com/v1/text:synthesize', {
    method: 'POST',
    headers: {
      Authorization: `Bearer ${accessToken}`,
      'X-Goog-User-Project': gcpProject,
      'Content-Type': 'application/json; charset=utf-8',
    },
    body: JSON.stringify({
      input: { text },
      voice: {
        languageCode: voiceCfg.languageCode,
        name: voiceCfg.voiceName,
      },
      audioConfig: {
        audioEncoding: 'LINEAR16',
        sampleRateHertz: 24000,
      },
    }),
    signal: AbortSignal.timeout(FETCH_TIMEOUT_MS),
  });
}

async function synthGcpTtsWav(tokenHolder, gcpProject, voiceCfg, text) {
  let res = await requestGcpTts(tokenHolder.token, gcpProject, voiceCfg, text);
  if (res.status === 401 && !process.env.GCP_ACCESS_TOKEN) {
    tokenHolder.token = getGcpAccessToken();
    res = await requestGcpTts(tokenHolder.token, gcpProject, voiceCfg, text);
  }
  if (!res.ok) {
    throw new Error(`Google Cloud TTS failed (${res.status}): ${await res.text()}`);
  }
  const body = await res.json();
  if (!body.audioContent) {
    throw new Error('Google Cloud TTS returned empty audioContent');
  }
  return Buffer.from(body.audioContent, 'base64');
}

function normalizeToMp3(rawWavBuffer, destMp3Path) {
  fs.mkdirSync(path.dirname(destMp3Path), { recursive: true });
  const tmpDir = fs.mkdtempSync(path.join(os.tmpdir(), 'fuwastudy-audio-'));
  const tmpWav = path.join(tmpDir, 'in.wav');
  const tmpMp3 = `${destMp3Path}.tmp.mp3`;
  try {
    fs.writeFileSync(tmpWav, rawWavBuffer);
    execFileSync(
      'ffmpeg',
      [
        '-y',
        '-hide_banner',
        '-loglevel',
        'error',
        '-i',
        tmpWav,
        '-ac',
        '1',
        '-ar',
        '24000',
        '-af',
        'loudnorm=I=-16:TP=-1.5:LRA=11',
        '-codec:a',
        'libmp3lame',
        '-b:a',
        '48k',
        tmpMp3,
      ],
      { stdio: 'inherit' },
    );
    fs.renameSync(tmpMp3, destMp3Path);
  } finally {
    fs.rmSync(tmpDir, { recursive: true, force: true });
    if (fs.existsSync(tmpMp3)) {
      fs.rmSync(tmpMp3, { force: true });
    }
  }
}

function buildManifestFromDisk() {
  const clips = {};
  for (const voiceId of ALL_VOICE_IDS) {
    const dir = path.join(audioRoot, voiceId);
    if (!fs.existsSync(dir)) continue;
    const keys = fs
      .readdirSync(dir, { withFileTypes: true })
      .filter((entry) => entry.isFile() && entry.name.endsWith('.mp3') && !entry.name.endsWith('.tmp.mp3'))
      .map((entry) => entry.name.slice(0, -4))
      .filter((key) => HEX_KEY_RE.test(key))
      .sort();
    if (keys.length > 0) {
      clips[voiceId] = keys;
    }
  }
  return {
    version: 1,
    generated_at: new Date().toISOString(),
    voices: [...ALL_VOICE_IDS],
    clips,
  };
}

function writeManifest() {
  const manifest = buildManifestFromDisk();
  fs.mkdirSync(audioRoot, { recursive: true });
  const tmpManifest = `${manifestPath}.tmp`;
  fs.writeFileSync(tmpManifest, `${JSON.stringify(manifest, null, 2)}\n`, 'utf8');
  fs.renameSync(tmpManifest, manifestPath);
  return manifest;
}

async function main() {
  const args = parseArgs(process.argv.slice(2));

  if (args.manifestOnly) {
    const manifest = writeManifest();
    const totalClips = Object.values(manifest.clips).reduce((sum, list) => sum + list.length, 0);
    console.log(
      `manifest.json updated (${totalClips} clips across ${Object.keys(manifest.clips).length} voices)`,
    );
    return;
  }

  const phrases = loadPhrases(args.phrasesJson);
  const selectedVoices = args.voices.map((id) => VOICE_CATALOG[id]);
  const needsGcp = selectedVoices.some((v) => v.provider === 'gcp_tts');
  const gcpProject = !args.dryRun && needsGcp ? resolveGcpProject(args.gcpProject) : args.gcpProject;
  const tokenHolder = {
    token: !args.dryRun && needsGcp ? getGcpAccessToken() : '',
  };

  let planned = 0;
  let generated = 0;
  let skipped = 0;

  console.log(
    `FuwaStudy audio pipeline: phrases=${phrases.length} voices=${args.voices.join(',')} dryRun=${args.dryRun} skipExisting=${args.skipExisting}`,
  );

  try {
    for (const voice of selectedVoices) {
      const matching = phrases.filter((p) => p.lang === voice.lang);
      console.log(`[voice] ${voice.id} (${voice.provider}, ${voice.lang}): ${matching.length} phrases`);

      for (const phrase of matching) {
        planned += 1;
        const outPath = path.join(audioRoot, voice.id, `${phrase.key}.mp3`);
        if (args.skipExisting && fs.existsSync(outPath)) {
          skipped += 1;
          continue;
        }
        const speakInput =
          voice.provider === 'voicevox' ? phrase.voicevox_text || phrase.text : phrase.text;
        if (args.dryRun) {
          if (planned <= 5) {
            console.log(`  [dry-run] ${voice.id}/${phrase.key}.mp3 <= "${speakInput}"`);
          }
          continue;
        }

        const wavBuf =
          voice.provider === 'voicevox'
            ? await synthVoicevoxWav(args.voicevoxUrl, voice.speaker, speakInput)
            : await synthGcpTtsWav(tokenHolder, gcpProject, voice, speakInput);
        normalizeToMp3(wavBuf, outPath);
        generated += 1;
        if (generated % 25 === 0) {
          console.log(`  [progress] generated=${generated} skipped=${skipped}`);
        }
      }
    }
  } finally {
    if (!args.dryRun && generated > 0) {
      writeManifest();
    }
  }

  if (args.dryRun) {
    console.log(`Dry-run complete: planned=${planned} skipped=${skipped} (no files written)`);
    return;
  }

  const manifest = writeManifest();
  const totalClips = Object.values(manifest.clips).reduce((sum, list) => sum + list.length, 0);
  console.log(
    `Generation complete: generated=${generated} skipped=${skipped} manifest_clips=${totalClips}`,
  );
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
