let activeAudio: HTMLAudioElement | null = null;
let activeAudioCancel: (() => void) | null = null;
let sharedAudioCtx: AudioContext | null = null;

function getAudioContext(): AudioContext | null {
  if (typeof window === 'undefined') return null;
  const Ctor =
    window.AudioContext ||
    (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
  if (!Ctor) return null;
  if (!sharedAudioCtx) {
    sharedAudioCtx = new Ctor();
  }
  return sharedAudioCtx;
}

export function stopSpeaking(): void {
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
  const rate = options.rate ?? 1.0;

  if (options.audioUrl && typeof Audio !== 'undefined') {
    const played = await tryPlayPreGeneratedAudio(options.audioUrl, rate);
    if (played) return;
  }

  if (typeof window === 'undefined' || !('speechSynthesis' in window)) {
    return;
  }
  const utterance = new SpeechSynthesisUtterance(options.text);
  utterance.lang = options.lang;
  utterance.rate = rate;
  utterance.pitch = options.lang === 'en-US' ? 1.0 : (options.pitch ?? 1.25);

  const preferredVoice = selectPreferredVoice(window.speechSynthesis.getVoices(), options.lang);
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
    const timeoutId = window.setTimeout(() => done(false), 1800);
    const done = (ok: boolean) => {
      if (settled) return;
      settled = true;
      window.clearTimeout(timeoutId);
      if (activeAudioCancel === cancel) activeAudioCancel = null;
      resolve(ok);
    };
    const cancel = () => done(false);
    activeAudioCancel = cancel;
    audio.oncanplaythrough = () => {
      audio
        .play()
        .then(() => done(true))
        .catch(() => done(false));
    };
    audio.onerror = () => done(false);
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
  if (ctx.state === 'suspended') {
    void ctx.resume();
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
