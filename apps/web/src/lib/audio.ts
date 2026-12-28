import {
  type AudioManifest,
  EMPTY_AUDIO_MANIFEST,
  type JapaneseVoiceId,
  VOICE_PREVIEW_TEXT_JA,
  type VoiceId,
  normalizeSpeakText,
  parseAudioManifest,
  resolveManifestAudioUrl,
} from '../domain/audioVoice';
import type { DomainSessionMode } from '../domain/pdcaSession';
import { loadAudioPreferences } from './audioPreferences';

type PreGeneratedPlayResult = 'played' | 'permanent_error' | 'transient_error';

let activeAudio: HTMLAudioElement | null = null;
let activeAudioCancel: (() => void) | null = null;
let sharedAudioCtx: AudioContext | null = null;
let cachedVoices: SpeechSynthesisVoice[] = [];
let speakSeq = 0;
let speechUnlocked = false;
let isSpeakingNow = false;
let speechFallbackTimer: number | null = null;
let cachedManifest: AudioManifest = EMPTY_AUDIO_MANIFEST;
let manifestLoaded = false;
let manifestPromise: Promise<AudioManifest> | null = null;
const failedAudioUrls = new Set<string>();
const speechActivityListeners = new Set<(speaking: boolean) => void>();
const audioUnlockListeners = new Set<() => void>();

function notifyAudioUnlocked(): void {
  for (const listener of audioUnlockListeners) {
    listener();
  }
}

function clearSpeechFallbackTimer(): void {
  if (speechFallbackTimer !== null && typeof window !== 'undefined') {
    window.clearTimeout(speechFallbackTimer);
    speechFallbackTimer = null;
  }
}

function setSpeechActivity(speaking: boolean): void {
  if (!speaking) {
    clearSpeechFallbackTimer();
  }
  if (isSpeakingNow === speaking) {
    return;
  }
  isSpeakingNow = speaking;
  for (const listener of speechActivityListeners) {
    listener(speaking);
  }
}

function armSpeechFallbackTimer(currentSeq: number, timeoutMs: number): void {
  clearSpeechFallbackTimer();
  if (typeof window === 'undefined') return;
  speechFallbackTimer = window.setTimeout(() => {
    speechFallbackTimer = null;
    if (currentSeq === speakSeq) {
      setSpeechActivity(false);
    }
  }, timeoutMs);
}

export function subscribeSpeechActivity(listener: (speaking: boolean) => void): () => void {
  speechActivityListeners.add(listener);
  return () => {
    speechActivityListeners.delete(listener);
  };
}

export function subscribeAudioUnlock(listener: () => void): () => void {
  audioUnlockListeners.add(listener);
  return () => {
    audioUnlockListeners.delete(listener);
  };
}

export function isSpeechActive(): boolean {
  return isSpeakingNow;
}

export function getSharedAudioContext(): AudioContext | null {
  if (typeof window === 'undefined') return null;
  const Ctor =
    window.AudioContext ||
    (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
  if (!Ctor) return null;
  if (!sharedAudioCtx || sharedAudioCtx.state === 'closed') {
    sharedAudioCtx = new Ctor();
  }
  return sharedAudioCtx;
}

function isAudioContextRunning(ctx: AudioContext): boolean {
  return (ctx.state as string) === 'running';
}

export function preloadAudioManifest(): Promise<AudioManifest> {
  if (manifestLoaded) {
    return Promise.resolve(cachedManifest);
  }
  if (manifestPromise) {
    return manifestPromise;
  }
  if (typeof fetch !== 'function') {
    return Promise.resolve(cachedManifest);
  }
  manifestPromise = fetch('/content/audio/manifest.json')
    .then(async (res) => {
      if (!res.ok) {
        manifestPromise = null;
        return EMPTY_AUDIO_MANIFEST;
      }
      const raw: unknown = await res.json();
      cachedManifest = parseAudioManifest(raw);
      manifestLoaded = true;
      manifestPromise = null;
      return cachedManifest;
    })
    .catch(() => {
      manifestPromise = null;
      return EMPTY_AUDIO_MANIFEST;
    });
  return manifestPromise;
}

export function resetAudioManifestCache(): void {
  cachedManifest = EMPTY_AUDIO_MANIFEST;
  manifestLoaded = false;
  manifestPromise = null;
  failedAudioUrls.clear();
}

function getSpeechSynthesis(): SpeechSynthesis | null {
  if (typeof window === 'undefined' || !window.speechSynthesis) {
    return null;
  }
  return window.speechSynthesis;
}

function refreshSpeechVoices(): SpeechSynthesisVoice[] {
  const synth = getSpeechSynthesis();
  if (!synth) {
    return [];
  }
  const voices = synth.getVoices();
  if (voices.length > 0) {
    cachedVoices = voices;
  }
  return cachedVoices.length > 0 ? cachedVoices : voices;
}

function warmUpSpeechSynthesis(): void {
  const synth = getSpeechSynthesis();
  if (!synth) {
    return;
  }
  refreshSpeechVoices();
  if (speechUnlocked) return;
  try {
    if (synth.paused) {
      synth.resume();
    }
    if (!synth.speaking && typeof SpeechSynthesisUtterance !== 'undefined') {
      const primer = new SpeechSynthesisUtterance('');
      primer.volume = 0;
      synth.speak(primer);
    }
    speechUnlocked = true;
  } catch {
    // Some embedded WebViews disallow empty utterances; voice list warm-up still applies.
  }
}

function unlockAudioPlayback(): boolean {
  let audioReady = true;
  const ctx = getSharedAudioContext();
  if (ctx) {
    if (!isAudioContextRunning(ctx)) {
      void ctx
        .resume()
        .then(() => {
          if (isAudioContextRunning(ctx)) {
            notifyAudioUnlocked();
          }
        })
        .catch(() => undefined);
    }
    try {
      if (typeof ctx.createBuffer === 'function' && typeof ctx.createBufferSource === 'function') {
        const silentBuffer = ctx.createBuffer(1, 1, 22050);
        const source = ctx.createBufferSource();
        source.buffer = silentBuffer;
        source.connect(ctx.destination);
        source.start(0);
      }
    } catch {
      // iOS Safari may throw while transitioning from suspended/interrupted; resume still unlocks.
    }
    audioReady = isAudioContextRunning(ctx);
    if (audioReady) {
      notifyAudioUnlocked();
    }
  }
  warmUpSpeechSynthesis();
  const speechReady = !getSpeechSynthesis() || speechUnlocked;
  return audioReady && speechReady;
}

export function installAudioUnlock(): () => void {
  if (typeof window === 'undefined') {
    return () => undefined;
  }

  let gestureAttached = false;
  let observedCtx: AudioContext | null = null;
  const handleVoicesChanged = () => {
    refreshSpeechVoices();
  };

  const synth = getSpeechSynthesis();
  if (synth) {
    refreshSpeechVoices();
    synth.addEventListener?.('voiceschanged', handleVoicesChanged);
  }

  const events: Array<'pointerdown' | 'touchstart' | 'touchend' | 'keydown'> = [
    'pointerdown',
    'touchstart',
    'touchend',
    'keydown',
  ];

  const detachGestureListeners = () => {
    if (!gestureAttached) return;
    gestureAttached = false;
    for (const evt of events) {
      window.removeEventListener(evt, handleGesture, true);
    }
  };

  const attachGestureListeners = () => {
    if (gestureAttached) return;
    gestureAttached = true;
    for (const evt of events) {
      window.addEventListener(evt, handleGesture, { capture: true, passive: true });
    }
  };

  const handleCtxStateChange = () => {
    if (!observedCtx) return;
    if (isAudioContextRunning(observedCtx)) {
      notifyAudioUnlocked();
    } else {
      attachGestureListeners();
    }
  };

  const bindCtxStateListener = () => {
    if (!sharedAudioCtx || observedCtx === sharedAudioCtx) return;
    observedCtx?.removeEventListener?.('statechange', handleCtxStateChange);
    observedCtx = sharedAudioCtx;
    observedCtx.addEventListener?.('statechange', handleCtxStateChange);
  };

  const handleGesture = () => {
    const unlocked = unlockAudioPlayback();
    bindCtxStateListener();
    if (unlocked) {
      detachGestureListeners();
    }
  };

  const handleVisibilityChange = () => {
    if (typeof document !== 'undefined' && document.hidden) {
      return;
    }
    if (sharedAudioCtx && !isAudioContextRunning(sharedAudioCtx)) {
      attachGestureListeners();
    }
  };

  attachGestureListeners();
  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', handleVisibilityChange);
  }

  return () => {
    detachGestureListeners();
    observedCtx?.removeEventListener?.('statechange', handleCtxStateChange);
    observedCtx = null;
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', handleVisibilityChange);
    }
    getSpeechSynthesis()?.removeEventListener?.('voiceschanged', handleVoicesChanged);
  };
}

export function stopSpeaking(): void {
  speakSeq += 1;
  if (activeAudioCancel) {
    activeAudioCancel();
    activeAudioCancel = null;
  }
  if (activeAudio) {
    activeAudio.onended = null;
    activeAudio.onpause = null;
    activeAudio.onerror = null;
    activeAudio.pause();
    activeAudio = null;
  }
  getSpeechSynthesis()?.cancel();
  setSpeechActivity(false);
}

function selectPreferredVoice(
  voices: SpeechSynthesisVoice[],
  lang: 'ja-JP' | 'en-US',
): SpeechSynthesisVoice | undefined {
  if (lang === 'en-US') {
    return (
      voices.find((v) => v.lang.toLowerCase().startsWith('en-us')) ||
      voices.find((v) => v.lang.toLowerCase().startsWith('en'))
    );
  }
  return voices.find((v) => v.lang.toLowerCase().startsWith('ja'));
}

function speakWithSynthesis(
  text: string,
  lang: 'ja-JP' | 'en-US',
  rate: number,
  currentSeq: number,
): void {
  const synth = getSpeechSynthesis();
  if (!synth || typeof SpeechSynthesisUtterance === 'undefined') {
    return;
  }
  if (synth.paused) {
    synth.resume();
  }
  const normalized = normalizeSpeakText(lang, text) || text;
  const utterance = new SpeechSynthesisUtterance(normalized);
  utterance.lang = lang;
  utterance.rate = rate;
  utterance.pitch = 1.0;

  const finishUtterance = () => {
    if (currentSeq === speakSeq) {
      setSpeechActivity(false);
    }
  };
  utterance.onend = finishUtterance;
  utterance.onerror = finishUtterance;

  const preferredVoice = selectPreferredVoice(refreshSpeechVoices(), lang);
  if (preferredVoice) {
    utterance.voice = preferredVoice;
  }
  setSpeechActivity(true);
  armSpeechFallbackTimer(currentSeq, 12000);
  synth.speak(utterance);
}

async function tryCandidateUrls(
  urls: string[],
  rate: number,
  currentSeq: number,
): Promise<boolean> {
  for (const url of urls) {
    if (failedAudioUrls.has(url)) continue;
    const outcome = await tryPlayPreGeneratedAudio(url, rate, currentSeq);
    if (currentSeq !== speakSeq) {
      return true;
    }
    if (outcome === 'played') {
      return true;
    }
    if (outcome === 'permanent_error') {
      failedAudioUrls.add(url);
    }
  }
  return false;
}

async function tryPlayManifestOrExplicitClip(
  options: {
    text: string;
    lang: 'ja-JP' | 'en-US';
    audioUrl?: string;
    sessionMode?: DomainSessionMode;
    voiceId?: VoiceId;
  },
  rate: number,
  currentSeq: number,
): Promise<boolean> {
  if (typeof Audio === 'undefined') {
    return false;
  }
  const prefs = loadAudioPreferences();
  const resolveNext = () =>
    resolveManifestAudioUrl({
      lang: options.lang,
      text: options.text,
      manifest: cachedManifest,
      jaVoice: prefs.jaVoice,
      bossClearVoice: prefs.bossClearVoice,
      sessionMode: options.sessionMode,
      explicitVoiceId: options.voiceId,
      excludeUrls: failedAudioUrls,
    });

  const primaryUrl = resolveNext() ?? options.audioUrl ?? null;
  if (!primaryUrl) {
    return false;
  }
  if (await tryCandidateUrls([primaryUrl], rate, currentSeq)) {
    return true;
  }
  const fallbackUrl = resolveNext();
  if (!fallbackUrl || fallbackUrl === primaryUrl) {
    return false;
  }
  return tryCandidateUrls([fallbackUrl], rate, currentSeq);
}

export async function speakQuestion(options: {
  text: string;
  lang: 'ja-JP' | 'en-US';
  audioUrl?: string;
  sessionMode?: DomainSessionMode;
  voiceId?: VoiceId;
  rate?: number;
}): Promise<void> {
  stopSpeaking();
  const currentSeq = speakSeq;
  const rate = options.rate ?? 1.0;

  if (!manifestLoaded && manifestPromise) {
    await manifestPromise;
    if (currentSeq !== speakSeq) {
      return;
    }
  }

  const handled = await tryPlayManifestOrExplicitClip(options, rate, currentSeq);
  if (handled || currentSeq !== speakSeq) {
    return;
  }
  speakWithSynthesis(options.text, options.lang, rate, currentSeq);
}

export function speakVoicePreview(voiceId: JapaneseVoiceId): Promise<void> {
  return speakQuestion({
    text: VOICE_PREVIEW_TEXT_JA,
    lang: 'ja-JP',
    voiceId,
    rate: 1.0,
  });
}

function cleanupFailedAudio(audio: HTMLAudioElement, currentSeq: number): void {
  audio.onended = null;
  audio.onpause = null;
  audio.onerror = null;
  audio.pause();
  if (activeAudio === audio) {
    activeAudio = null;
  }
  if (currentSeq === speakSeq) {
    setSpeechActivity(false);
  }
}

function tryPlayPreGeneratedAudio(
  url: string,
  rate: number,
  currentSeq: number,
): Promise<PreGeneratedPlayResult> {
  return new Promise((resolve) => {
    const audio = new Audio(url);
    audio.playbackRate = rate;
    activeAudio = audio;
    let settled = false;
    let playbackStarted = false;
    const timeoutId = window.setTimeout(() => done('transient_error'), 1200);

    const onPlaybackEnd = () => {
      if (activeAudio === audio) {
        activeAudio = null;
      }
      if (currentSeq === speakSeq) {
        setSpeechActivity(false);
      }
    };

    const done = (result: PreGeneratedPlayResult) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timeoutId);
      audio.oncanplaythrough = null;
      if (result !== 'played') {
        cleanupFailedAudio(audio, currentSeq);
      }
      if (activeAudioCancel === cancel) {
        activeAudioCancel = null;
      }
      resolve(result);
    };

    const cancel = () => done('transient_error');
    activeAudioCancel = cancel;

    audio.onended = onPlaybackEnd;
    audio.onpause = () => {
      if (playbackStarted) {
        onPlaybackEnd();
      }
    };
    audio.onerror = () => {
      if (playbackStarted) {
        onPlaybackEnd();
        return;
      }
      done('permanent_error');
    };

    audio.oncanplaythrough = () => {
      if (settled) return;
      audio.oncanplaythrough = null;
      playbackStarted = true;
      setSpeechActivity(true);
      armSpeechFallbackTimer(currentSeq, 15000);
      audio
        .play()
        .then(() => {
          if (settled) {
            audio.pause();
            return;
          }
          done('played');
        })
        .catch(() => {
          playbackStarted = false;
          done('transient_error');
        });
    };

    if (typeof audio.load === 'function') {
      audio.load();
    }
  });
}

function getChimeNotes(kind: 'tap' | 'correct' | 'fanfare' | 'gentle'): number[] {
  switch (kind) {
    case 'fanfare':
      return [523.25, 659.25, 783.99, 1046.5];
    case 'correct':
      return [587.33, 880.0];
    case 'gentle':
      return [440.0, 523.25];
    case 'tap':
      return [660.0];
  }
}

export function playSparkleChime(kind: 'tap' | 'correct' | 'fanfare' | 'gentle'): void {
  const ctx = getSharedAudioContext();
  if (!ctx) return;
  if (!isAudioContextRunning(ctx)) {
    void ctx.resume().catch(() => undefined);
  }
  const now = ctx.currentTime;
  const notes = getChimeNotes(kind);

  notes.forEach((freq, i) => {
    const osc = ctx.createOscillator();
    const gain = ctx.createGain();
    osc.type = 'sine';
    osc.frequency.setValueAtTime(freq, now + i * 0.08);
    gain.gain.setValueAtTime(0.001, now + i * 0.08);
    gain.gain.exponentialRampToValueAtTime(0.14, now + i * 0.08 + 0.02);
    gain.gain.exponentialRampToValueAtTime(0.001, now + i * 0.08 + 0.24);
    osc.connect(gain);
    gain.connect(ctx.destination);
    osc.start(now + i * 0.08);
    osc.stop(now + i * 0.08 + 0.26);
  });
}
