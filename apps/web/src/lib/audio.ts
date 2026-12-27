let activeAudio: HTMLAudioElement | null = null;
let activeAudioCancel: (() => void) | null = null;
let sharedAudioCtx: AudioContext | null = null;
let cachedVoices: SpeechSynthesisVoice[] = [];
let speakSeq = 0;
let speechUnlocked = false;
const failedAudioUrls = new Set<string>();

function getAudioContext(): AudioContext | null {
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

function refreshSpeechVoices(): SpeechSynthesisVoice[] {
  if (typeof window === 'undefined' || !('speechSynthesis' in window)) {
    return [];
  }
  const voices = window.speechSynthesis.getVoices();
  if (voices.length > 0) {
    cachedVoices = voices;
  }
  return cachedVoices.length > 0 ? cachedVoices : voices;
}

function warmUpSpeechSynthesis(): void {
  if (typeof window === 'undefined' || !('speechSynthesis' in window)) {
    return;
  }
  refreshSpeechVoices();
  if (speechUnlocked) return;
  try {
    if (window.speechSynthesis.paused) {
      window.speechSynthesis.resume();
    }
    if (!window.speechSynthesis.speaking && typeof SpeechSynthesisUtterance !== 'undefined') {
      const primer = new SpeechSynthesisUtterance('');
      primer.volume = 0;
      window.speechSynthesis.speak(primer);
    }
    speechUnlocked = true;
  } catch {
    // Some embedded WebViews disallow empty utterances; voice list warm-up still applies.
  }
}

function unlockAudioPlayback(): boolean {
  let audioReady = true;
  const ctx = getAudioContext();
  if (ctx) {
    if (!isAudioContextRunning(ctx)) {
      void ctx.resume().catch(() => undefined);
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
  }
  warmUpSpeechSynthesis();
  return audioReady && speechUnlocked;
}

export function installAudioUnlock(): () => void {
  if (typeof window === 'undefined') {
    return () => undefined;
  }

  let gestureAttached = false;
  const handleVoicesChanged = () => {
    refreshSpeechVoices();
  };

  if ('speechSynthesis' in window) {
    refreshSpeechVoices();
    window.speechSynthesis.addEventListener?.('voiceschanged', handleVoicesChanged);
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

  const handleGesture = () => {
    if (unlockAudioPlayback()) {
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
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', handleVisibilityChange);
    }
    if ('speechSynthesis' in window) {
      window.speechSynthesis.removeEventListener?.('voiceschanged', handleVoicesChanged);
    }
  };
}

export function stopSpeaking(): void {
  speakSeq += 1;
  if (activeAudioCancel) {
    activeAudioCancel();
    activeAudioCancel = null;
  }
  if (activeAudio) {
    activeAudio.pause();
    activeAudio = null;
  }
  if (typeof window !== 'undefined' && 'speechSynthesis' in window) {
    window.speechSynthesis.cancel();
  }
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

export async function speakQuestion(options: {
  text: string;
  lang: 'ja-JP' | 'en-US';
  audioUrl?: string;
  rate?: number;
  pitch?: number;
}): Promise<void> {
  stopSpeaking();
  const currentSeq = speakSeq;
  const rate = options.rate ?? 1.0;

  if (options.audioUrl && typeof Audio !== 'undefined' && !failedAudioUrls.has(options.audioUrl)) {
    const played = await tryPlayPreGeneratedAudio(options.audioUrl, rate);
    if (currentSeq !== speakSeq) {
      return;
    }
    if (played) return;
    failedAudioUrls.add(options.audioUrl);
  }

  if (currentSeq !== speakSeq) {
    return;
  }
  if (typeof window === 'undefined' || !('speechSynthesis' in window)) {
    return;
  }
  if (window.speechSynthesis.paused) {
    window.speechSynthesis.resume();
  }
  const utterance = new SpeechSynthesisUtterance(options.text);
  utterance.lang = options.lang;
  utterance.rate = rate;
  utterance.pitch = options.lang === 'en-US' ? 1.0 : (options.pitch ?? 1.25);

  const preferredVoice = selectPreferredVoice(refreshSpeechVoices(), options.lang);
  if (preferredVoice) {
    utterance.voice = preferredVoice;
  }
  window.speechSynthesis.speak(utterance);
}

function tryPlayPreGeneratedAudio(url: string, rate: number): Promise<boolean> {
  return new Promise((resolve) => {
    const audio = new Audio(url);
    audio.playbackRate = rate;
    activeAudio = audio;
    let settled = false;
    const timeoutId = window.setTimeout(() => done(false), 1200);
    const done = (ok: boolean) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timeoutId);
      audio.oncanplaythrough = null;
      audio.onerror = null;
      if (!ok) {
        audio.pause();
        if (activeAudio === audio) activeAudio = null;
      }
      if (activeAudioCancel === cancel) activeAudioCancel = null;
      resolve(ok);
    };
    const cancel = () => done(false);
    activeAudioCancel = cancel;
    audio.oncanplaythrough = () => {
      if (settled) return;
      audio.oncanplaythrough = null;
      audio
        .play()
        .then(() => {
          if (settled) {
            audio.pause();
            return;
          }
          done(true);
        })
        .catch(() => done(false));
    };
    audio.onerror = () => done(false);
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
  const ctx = getAudioContext();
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
