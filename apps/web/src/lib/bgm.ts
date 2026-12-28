import {
  type BgmNote,
  type BgmScene,
  type BgmScore,
  beatDurationSec,
  computeTargetBgmGain,
  getBgmScore,
  shouldBgmPlay,
} from '../domain/bgmScore';
import {
  getSharedAudioContext,
  isSpeechActive,
  subscribeAudioUnlock,
  subscribeSpeechActivity,
} from './audio';

const SCHEDULER_INTERVAL_MS = 120;
const SCHEDULE_AHEAD_SEC = 0.28;
const FADE_DISCONNECT_DELAY_MS = 140;

interface BgmDesiredState {
  enabled: boolean;
  scene: BgmScene | null;
  audioOff: boolean;
}

let desired: BgmDesiredState = {
  enabled: false,
  scene: null,
  audioOff: false,
};

let activeScene: BgmScene | null = null;
let schedulerId: number | null = null;
let masterGain: GainNode | null = null;
let melodyIdx = 0;
let harmonyIdx = 0;
let nextMelodyTime = 0;
let nextHarmonyTime = 0;
let currentTargetGain = 0;

function isDocumentHidden(): boolean {
  return typeof document !== 'undefined' && Boolean(document.hidden);
}

function canSynthesizeWith(ctx: AudioContext): boolean {
  return (
    (ctx.state as string) === 'running' &&
    typeof ctx.createGain === 'function' &&
    typeof ctx.createOscillator === 'function'
  );
}

function applyGainRamp(gainNode: GainNode, target: number, now: number, timeConstant = 0.06): void {
  currentTargetGain = target;
  if (typeof gainNode.gain.setTargetAtTime === 'function') {
    gainNode.gain.setTargetAtTime(target, now, timeConstant);
  } else {
    gainNode.gain.value = target;
  }
}

function scheduleTone(
  ctx: AudioContext,
  destination: AudioNode,
  note: BgmNote,
  startTime: number,
  durationSec: number,
  wave: OscillatorType,
  peakMultiplier: number,
): void {
  if (note.freqHz <= 0 || durationSec <= 0) {
    return;
  }
  const peak = Math.max(0.001, (note.gain ?? 1) * peakMultiplier);
  const attackEnd = startTime + Math.min(0.025, durationSec * 0.25);
  const stopTime = startTime + Math.max(0.06, durationSec * 0.92);

  try {
    const osc = ctx.createOscillator();
    const env = ctx.createGain();
    osc.type = wave;
    osc.frequency.setValueAtTime(note.freqHz, startTime);
    env.gain.setValueAtTime(0.0005, startTime);
    env.gain.linearRampToValueAtTime(peak, attackEnd);
    env.gain.exponentialRampToValueAtTime(0.0005, stopTime);
    osc.connect(env);
    env.connect(destination);
    osc.start(startTime);
    osc.stop(stopTime + 0.02);
  } catch {
    // AudioContext transitions on iOS Safari must never crash the UI.
  }
}

function scheduleVoiceTrack(
  ctx: AudioContext,
  destination: AudioNode,
  notes: readonly BgmNote[],
  bpm: number,
  wave: OscillatorType,
  peakMultiplier: number,
  cursor: { index: number; nextTime: number },
  horizon: number,
): void {
  if (notes.length === 0) return;
  let guard = 0;
  while (cursor.nextTime < horizon && guard < 16) {
    const note = notes[cursor.index % notes.length];
    if (!note) break;
    const dur = beatDurationSec(bpm, note.durationBeats);
    if (dur <= 0) break;
    scheduleTone(ctx, destination, note, cursor.nextTime, dur, wave, peakMultiplier);
    cursor.nextTime += dur;
    cursor.index = (cursor.index + 1) % notes.length;
    guard += 1;
  }
}

function tickScheduler(): void {
  if (!activeScene || !masterGain) {
    stopEngine();
    return;
  }
  const ctx = getSharedAudioContext();
  if (!ctx || !canSynthesizeWith(ctx)) {
    stopEngine();
    return;
  }
  const score = getBgmScore(activeScene);
  const now = ctx.currentTime;
  const horizon = now + SCHEDULE_AHEAD_SEC;

  if (nextMelodyTime < now - 0.1 || nextHarmonyTime < now - 0.1) {
    melodyIdx = 0;
    harmonyIdx = 0;
    nextMelodyTime = now + 0.04;
    nextHarmonyTime = now + 0.04;
  }

  const melodyCursor = { index: melodyIdx, nextTime: nextMelodyTime };
  scheduleVoiceTrack(
    ctx,
    masterGain,
    score.melody,
    score.bpm,
    'triangle',
    0.85,
    melodyCursor,
    horizon,
  );
  melodyIdx = melodyCursor.index;
  nextMelodyTime = melodyCursor.nextTime;

  const harmonyCursor = { index: harmonyIdx, nextTime: nextHarmonyTime };
  scheduleVoiceTrack(
    ctx,
    masterGain,
    score.harmony,
    score.bpm,
    'sine',
    0.55,
    harmonyCursor,
    horizon,
  );
  harmonyIdx = harmonyCursor.index;
  nextHarmonyTime = harmonyCursor.nextTime;
}

function updateDuckingGain(score: BgmScore): void {
  if (!masterGain) return;
  const ctx = getSharedAudioContext();
  if (!ctx) return;
  const target = computeTargetBgmGain(score.baseGain, score.duckedGainRatio, isSpeechActive());
  applyGainRamp(masterGain, target, ctx.currentTime);
}

function disconnectGainSafely(node: GainNode): void {
  try {
    node.disconnect();
  } catch {
    // Ignore already disconnected audio nodes.
  }
}

function stopEngine(): void {
  if (schedulerId !== null && typeof window !== 'undefined') {
    window.clearInterval(schedulerId);
    schedulerId = null;
  }
  const prevGain = masterGain;
  masterGain = null;
  activeScene = null;
  currentTargetGain = 0;

  if (prevGain) {
    const ctx = getSharedAudioContext();
    if (ctx && typeof window !== 'undefined') {
      try {
        applyGainRamp(prevGain, 0, ctx.currentTime, 0.025);
        window.setTimeout(() => disconnectGainSafely(prevGain), FADE_DISCONNECT_DELAY_MS);
      } catch {
        disconnectGainSafely(prevGain);
      }
    } else {
      disconnectGainSafely(prevGain);
    }
  }
}

function startEngine(ctx: AudioContext, scene: BgmScene): void {
  stopEngine();
  if (typeof window === 'undefined') return;
  const score = getBgmScore(scene);
  try {
    const gain = ctx.createGain();
    const target = computeTargetBgmGain(score.baseGain, score.duckedGainRatio, isSpeechActive());
    gain.gain.setValueAtTime(0.0005, ctx.currentTime);
    gain.connect(ctx.destination);
    applyGainRamp(gain, target, ctx.currentTime);

    masterGain = gain;
    activeScene = scene;
    melodyIdx = 0;
    harmonyIdx = 0;
    nextMelodyTime = ctx.currentTime + 0.04;
    nextHarmonyTime = ctx.currentTime + 0.04;

    tickScheduler();
    if (activeScene && masterGain) {
      schedulerId = window.setInterval(tickScheduler, SCHEDULER_INTERVAL_MS);
    }
  } catch {
    stopEngine();
  }
}

function evaluatePlayback(): void {
  const play = shouldBgmPlay({
    enabled: desired.enabled,
    scene: desired.scene,
    audioOff: desired.audioOff,
    documentHidden: isDocumentHidden(),
  });
  if (!play || !desired.scene) {
    stopEngine();
    return;
  }
  const ctx = getSharedAudioContext();
  if (!ctx || !canSynthesizeWith(ctx)) {
    stopEngine();
    return;
  }
  if (activeScene === desired.scene && masterGain) {
    updateDuckingGain(getBgmScore(activeScene));
    return;
  }
  startEngine(ctx, desired.scene);
}

export function syncBgmState(next: {
  enabled: boolean;
  scene: BgmScene | null;
  audioOff?: boolean;
}): void {
  desired = {
    enabled: next.enabled,
    scene: next.scene,
    audioOff: Boolean(next.audioOff),
  };
  evaluatePlayback();
}

export function stopBgm(): void {
  desired = { enabled: false, scene: null, audioOff: false };
  stopEngine();
}

export function isBgmPlaying(): boolean {
  return activeScene !== null && schedulerId !== null;
}

export function getBgmCurrentGain(): number {
  return currentTargetGain;
}

export function installBgmLifecycle(): () => void {
  const unsubUnlock = subscribeAudioUnlock(() => {
    evaluatePlayback();
  });
  const unsubSpeech = subscribeSpeechActivity(() => {
    if (activeScene) {
      updateDuckingGain(getBgmScore(activeScene));
    }
  });
  const handleVisibilityChange = () => {
    evaluatePlayback();
  };
  if (typeof document !== 'undefined') {
    document.addEventListener('visibilitychange', handleVisibilityChange);
  }
  return () => {
    unsubUnlock();
    unsubSpeech();
    if (typeof document !== 'undefined') {
      document.removeEventListener('visibilitychange', handleVisibilityChange);
    }
    stopBgm();
  };
}
