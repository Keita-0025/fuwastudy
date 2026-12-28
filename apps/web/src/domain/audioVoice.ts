import type { DomainSessionMode } from './pdcaSession';

export type SpeakLang = 'ja-JP' | 'en-US';

export type JapaneseVoiceId = 'hau' | 'tsumugi' | 'metan' | 'zundamon' | 'woman_clear';

export type EnglishVoiceId = 'en_leda' | 'en_clear';

export type VoiceId = JapaneseVoiceId | EnglishVoiceId;

export interface VoiceOption {
  id: JapaneseVoiceId;
  label: string;
  description: string;
  emoji: string;
}

export interface AudioPreferences {
  jaVoice: JapaneseVoiceId;
  bossClearVoice: boolean;
  bgmEnabled: boolean;
}

export interface AudioManifest {
  version: number;
  clips: Readonly<Record<string, ReadonlySet<string>>>;
}

export const DEFAULT_JAPANESE_VOICE: JapaneseVoiceId = 'hau';

export const JAPANESE_VOICES: readonly VoiceOption[] = [
  {
    id: 'hau',
    label: 'やさしい おねえさん',
    description: 'ききやすくて ふわふわ',
    emoji: '🌸',
  },
  {
    id: 'tsumugi',
    label: 'げんきな おねえさん',
    description: 'あかるく ハキハキ',
    emoji: '🌻',
  },
  {
    id: 'metan',
    label: 'しっかり おねえさん',
    description: 'はっきり きれいな こえ',
    emoji: '💎',
  },
  {
    id: 'zundamon',
    label: 'ずんだもん',
    description: 'げんきな ようせい',
    emoji: '🌱',
  },
  {
    id: 'woman_clear',
    label: 'おんなのひとの こえ',
    description: 'くせがなく はっきり',
    emoji: '✨',
  },
];

export const VOICEVOX_CREDIT = 'VOICEVOX:雨晴はう・春日部つむぎ・四国めたん・ずんだもん';

export const VOICE_PREVIEW_TEXT_JA = 'あ！ありの「あ」はどれかな？ すごいよ！せいかい！';

export const DEFAULT_AUDIO_PREFERENCES: AudioPreferences = {
  jaVoice: DEFAULT_JAPANESE_VOICE,
  bossClearVoice: true,
  bgmEnabled: true,
};

export const EMPTY_AUDIO_MANIFEST: AudioManifest = {
  version: 1,
  clips: {},
};

const VALID_JA_VOICE_IDS: ReadonlySet<string> = new Set(JAPANESE_VOICES.map((v) => v.id));

const SHA256_K: readonly number[] = [
  0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
  0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
  0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
  0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
  0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
  0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
  0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
  0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
];

const SHA256_INIT: readonly number[] = [
  0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19,
];

function rotr32(value: number, bits: number): number {
  return (value >>> bits) | (value << (32 - bits));
}

function encodeUtf8Bytes(input: string): Uint8Array {
  const bytes: number[] = [];
  for (let i = 0; i < input.length; i += 1) {
    const code = input.codePointAt(i);
    if (code === undefined) break;
    if (code > 0xffff) {
      i += 1;
    }
    if (code <= 0x7f) {
      bytes.push(code);
    } else if (code <= 0x7ff) {
      bytes.push(0xc0 | (code >>> 6), 0x80 | (code & 0x3f));
    } else if (code <= 0xffff) {
      bytes.push(0xe0 | (code >>> 12), 0x80 | ((code >>> 6) & 0x3f), 0x80 | (code & 0x3f));
    } else {
      bytes.push(
        0xf0 | (code >>> 18),
        0x80 | ((code >>> 12) & 0x3f),
        0x80 | ((code >>> 6) & 0x3f),
        0x80 | (code & 0x3f),
      );
    }
  }
  return Uint8Array.from(bytes);
}

function padSha256Bytes(bytes: Uint8Array): Uint8Array {
  const bitLen = bytes.length * 8;
  const totalLen = Math.ceil((bytes.length + 9) / 64) * 64;
  const padded = new Uint8Array(totalLen);
  padded.set(bytes);
  padded[bytes.length] = 0x80;
  const view = new DataView(padded.buffer);
  const highBits = Math.floor(bitLen / 0x100000000);
  const lowBits = bitLen >>> 0;
  view.setUint32(totalLen - 8, highBits, false);
  view.setUint32(totalLen - 4, lowBits, false);
  return padded;
}

function uint32At(arr: readonly number[] | Uint32Array, index: number): number {
  return arr[index] ?? 0;
}

function expandMessageSchedule(view: DataView, offset: number, w: Uint32Array): void {
  for (let i = 0; i < 16; i += 1) {
    w[i] = view.getUint32(offset + i * 4, false);
  }
  for (let i = 16; i < 64; i += 1) {
    const w15 = uint32At(w, i - 15);
    const w2 = uint32At(w, i - 2);
    const w16 = uint32At(w, i - 16);
    const w7 = uint32At(w, i - 7);
    const s0 = rotr32(w15, 7) ^ rotr32(w15, 18) ^ (w15 >>> 3);
    const s1 = rotr32(w2, 17) ^ rotr32(w2, 19) ^ (w2 >>> 10);
    w[i] = (w16 + s0 + w7 + s1) >>> 0;
  }
}

function compressSha256Block(hash: Uint32Array, w: Uint32Array): void {
  let a = uint32At(hash, 0);
  let b = uint32At(hash, 1);
  let c = uint32At(hash, 2);
  let d = uint32At(hash, 3);
  let e = uint32At(hash, 4);
  let f = uint32At(hash, 5);
  let g = uint32At(hash, 6);
  let h = uint32At(hash, 7);

  for (let i = 0; i < 64; i += 1) {
    const s1 = rotr32(e, 6) ^ rotr32(e, 11) ^ rotr32(e, 25);
    const ch = (e & f) ^ (~e & g);
    const temp1 = (h + s1 + ch + uint32At(SHA256_K, i) + uint32At(w, i)) >>> 0;
    const s0 = rotr32(a, 2) ^ rotr32(a, 13) ^ rotr32(a, 22);
    const maj = (a & b) ^ (a & c) ^ (b & c);
    const temp2 = (s0 + maj) >>> 0;

    h = g;
    g = f;
    f = e;
    e = (d + temp1) >>> 0;
    d = c;
    c = b;
    b = a;
    a = (temp1 + temp2) >>> 0;
  }

  hash[0] = (uint32At(hash, 0) + a) >>> 0;
  hash[1] = (uint32At(hash, 1) + b) >>> 0;
  hash[2] = (uint32At(hash, 2) + c) >>> 0;
  hash[3] = (uint32At(hash, 3) + d) >>> 0;
  hash[4] = (uint32At(hash, 4) + e) >>> 0;
  hash[5] = (uint32At(hash, 5) + f) >>> 0;
  hash[6] = (uint32At(hash, 6) + g) >>> 0;
  hash[7] = (uint32At(hash, 7) + h) >>> 0;
}

function sha256HexPrefix(input: string, hexChars: number): string {
  const padded = padSha256Bytes(encodeUtf8Bytes(input));
  const view = new DataView(padded.buffer);
  const hash = Uint32Array.from(SHA256_INIT);
  const w = new Uint32Array(64);

  for (let offset = 0; offset < padded.length; offset += 64) {
    expandMessageSchedule(view, offset, w);
    compressSha256Block(hash, w);
  }

  let hex = '';
  for (let i = 0; i < hash.length && hex.length < hexChars; i += 1) {
    hex += uint32At(hash, i).toString(16).padStart(8, '0');
  }
  return hex.slice(0, hexChars);
}

export function normalizeAudioLang(lang: string): SpeakLang {
  return lang.trim().toLowerCase().startsWith('en') ? 'en-US' : 'ja-JP';
}

export function normalizeSpeakText(lang: SpeakLang | string, text: string): string {
  const normLang = normalizeAudioLang(lang);
  if (normLang === 'ja-JP') {
    return text.replace(/[\s\u0085\u3000\ufeff]+/g, '');
  }
  return text.replace(/[\s\u0085\u3000\ufeff]+/g, ' ').trim();
}

export function computeAudioClipKey(lang: SpeakLang | string, text: string): string {
  const normLang = normalizeAudioLang(lang);
  const normText = normalizeSpeakText(normLang, text);
  if (!normText) {
    return '';
  }
  return sha256HexPrefix(`${normLang}\n${normText}`, 16);
}

export function isJapaneseVoiceId(value: unknown): value is JapaneseVoiceId {
  return typeof value === 'string' && VALID_JA_VOICE_IDS.has(value);
}

export function parseAudioPreferences(raw: string | null | undefined): AudioPreferences {
  if (!raw) {
    return { ...DEFAULT_AUDIO_PREFERENCES };
  }
  try {
    const parsed: unknown = JSON.parse(raw);
    if (!parsed || typeof parsed !== 'object') {
      return { ...DEFAULT_AUDIO_PREFERENCES };
    }
    const obj = parsed as Record<string, unknown>;
    return {
      jaVoice: isJapaneseVoiceId(obj.jaVoice) ? obj.jaVoice : DEFAULT_AUDIO_PREFERENCES.jaVoice,
      bossClearVoice:
        typeof obj.bossClearVoice === 'boolean'
          ? obj.bossClearVoice
          : DEFAULT_AUDIO_PREFERENCES.bossClearVoice,
      bgmEnabled:
        typeof obj.bgmEnabled === 'boolean' ? obj.bgmEnabled : DEFAULT_AUDIO_PREFERENCES.bgmEnabled,
    };
  } catch {
    return { ...DEFAULT_AUDIO_PREFERENCES };
  }
}

export function serializeAudioPreferences(prefs: AudioPreferences): string {
  return JSON.stringify({
    jaVoice: isJapaneseVoiceId(prefs.jaVoice) ? prefs.jaVoice : DEFAULT_AUDIO_PREFERENCES.jaVoice,
    bossClearVoice: Boolean(prefs.bossClearVoice),
    bgmEnabled: Boolean(prefs.bgmEnabled),
  });
}

function parseClipKeySet(list: unknown): ReadonlySet<string> | null {
  if (!Array.isArray(list)) {
    return null;
  }
  const keys = new Set<string>();
  for (const item of list) {
    if (typeof item === 'string' && item.length > 0) {
      keys.add(item);
    }
  }
  return keys.size > 0 ? keys : null;
}

export function parseAudioManifest(raw: unknown): AudioManifest {
  if (!raw || typeof raw !== 'object') {
    return EMPTY_AUDIO_MANIFEST;
  }
  const obj = raw as Record<string, unknown>;
  const version = typeof obj.version === 'number' && Number.isFinite(obj.version) ? obj.version : 1;
  const rawClips = obj.clips;
  if (!rawClips || typeof rawClips !== 'object') {
    return { version, clips: {} };
  }
  const clips: Record<string, ReadonlySet<string>> = {};
  for (const [voiceId, list] of Object.entries(rawClips as Record<string, unknown>)) {
    const keys = parseClipKeySet(list);
    if (keys) {
      clips[voiceId] = keys;
    }
  }
  return { version, clips };
}

export function isBossAudioSession(mode?: DomainSessionMode): boolean {
  return mode === 'crown_test' || mode === 'revenge' || mode === 'surprise_mastery';
}

export function resolveVoicePriority(params: {
  lang: SpeakLang;
  jaVoice: JapaneseVoiceId;
  bossClearVoice: boolean;
  sessionMode?: DomainSessionMode;
  explicitVoiceId?: VoiceId;
}): VoiceId[] {
  if (params.explicitVoiceId) {
    return [params.explicitVoiceId];
  }
  const useBossVoice = isBossAudioSession(params.sessionMode) && params.bossClearVoice;
  if (params.lang === 'en-US') {
    return useBossVoice ? ['en_clear', 'en_leda'] : ['en_leda', 'en_clear'];
  }
  const selected = isJapaneseVoiceId(params.jaVoice) ? params.jaVoice : DEFAULT_JAPANESE_VOICE;
  if (selected === 'woman_clear') {
    return ['woman_clear'];
  }
  return useBossVoice ? ['woman_clear', selected] : [selected, 'woman_clear'];
}

export function resolveManifestAudioUrl(params: {
  lang: SpeakLang;
  text: string;
  manifest: AudioManifest;
  jaVoice: JapaneseVoiceId;
  bossClearVoice: boolean;
  sessionMode?: DomainSessionMode;
  explicitVoiceId?: VoiceId;
  excludeUrls?: ReadonlySet<string>;
}): string | null {
  const clipKey = computeAudioClipKey(params.lang, params.text);
  if (!clipKey) {
    return null;
  }
  const candidates = resolveVoicePriority({
    lang: params.lang,
    jaVoice: params.jaVoice,
    bossClearVoice: params.bossClearVoice,
    sessionMode: params.sessionMode,
    explicitVoiceId: params.explicitVoiceId,
  });
  for (const voiceId of candidates) {
    if (params.manifest.clips[voiceId]?.has(clipKey)) {
      const url = `/content/audio/${voiceId}/${clipKey}.mp3`;
      if (!params.excludeUrls?.has(url)) {
        return url;
      }
    }
  }
  return null;
}
