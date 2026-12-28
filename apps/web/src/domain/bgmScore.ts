import { isBossAudioSession } from './audioVoice';
import type { DomainSessionMode } from './pdcaSession';

export type BgmScene = 'home' | 'practice' | 'boss';

export type BgmAppView = 'profile_select' | 'home' | 'play' | 'gacha' | 'letters' | 'parent';

export interface BgmNote {
  freqHz: number;
  durationBeats: number;
  gain?: number;
}

export interface BgmScore {
  scene: BgmScene;
  bpm: number;
  baseGain: number;
  duckedGainRatio: number;
  melody: readonly BgmNote[];
  harmony: readonly BgmNote[];
}

const NOTE = {
  REST: 0,
  C4: 261.63,
  D4: 293.66,
  E4: 329.63,
  F4: 349.23,
  G4: 392.0,
  A4: 440.0,
  B4: 493.88,
  C5: 523.25,
  D5: 587.33,
  E5: 659.25,
  F5: 698.46,
  G5: 783.99,
  A5: 880.0,
} as const;

const HOME_SCORE: BgmScore = {
  scene: 'home',
  bpm: 94,
  baseGain: 0.052,
  duckedGainRatio: 0.25,
  melody: [
    { freqHz: NOTE.E5, durationBeats: 1 },
    { freqHz: NOTE.G5, durationBeats: 1 },
    { freqHz: NOTE.A5, durationBeats: 1 },
    { freqHz: NOTE.G5, durationBeats: 1 },
    { freqHz: NOTE.E5, durationBeats: 1.5 },
    { freqHz: NOTE.D5, durationBeats: 0.5 },
    { freqHz: NOTE.C5, durationBeats: 2 },
    { freqHz: NOTE.D5, durationBeats: 1 },
    { freqHz: NOTE.E5, durationBeats: 1 },
    { freqHz: NOTE.G5, durationBeats: 1.5 },
    { freqHz: NOTE.E5, durationBeats: 0.5 },
    { freqHz: NOTE.D5, durationBeats: 2 },
    { freqHz: NOTE.REST, durationBeats: 2 },
  ],
  harmony: [
    { freqHz: NOTE.C4, durationBeats: 4, gain: 0.42 },
    { freqHz: NOTE.A4, durationBeats: 4, gain: 0.32 },
    { freqHz: NOTE.F4, durationBeats: 4, gain: 0.38 },
    { freqHz: NOTE.G4, durationBeats: 4, gain: 0.35 },
  ],
};

const PRACTICE_SCORE: BgmScore = {
  scene: 'practice',
  bpm: 106,
  baseGain: 0.045,
  duckedGainRatio: 0.25,
  melody: [
    { freqHz: NOTE.C5, durationBeats: 1 },
    { freqHz: NOTE.E5, durationBeats: 1 },
    { freqHz: NOTE.G5, durationBeats: 1 },
    { freqHz: NOTE.E5, durationBeats: 1 },
    { freqHz: NOTE.F5, durationBeats: 1 },
    { freqHz: NOTE.E5, durationBeats: 1 },
    { freqHz: NOTE.D5, durationBeats: 2 },
    { freqHz: NOTE.E5, durationBeats: 1 },
    { freqHz: NOTE.D5, durationBeats: 1 },
    { freqHz: NOTE.C5, durationBeats: 1 },
    { freqHz: NOTE.D5, durationBeats: 1 },
    { freqHz: NOTE.E5, durationBeats: 2 },
    { freqHz: NOTE.C5, durationBeats: 2 },
  ],
  harmony: [
    { freqHz: NOTE.C4, durationBeats: 2, gain: 0.35 },
    { freqHz: NOTE.G4, durationBeats: 2, gain: 0.28 },
    { freqHz: NOTE.F4, durationBeats: 2, gain: 0.35 },
    { freqHz: NOTE.G4, durationBeats: 2, gain: 0.28 },
    { freqHz: NOTE.A4, durationBeats: 2, gain: 0.3 },
    { freqHz: NOTE.F4, durationBeats: 2, gain: 0.32 },
    { freqHz: NOTE.G4, durationBeats: 2, gain: 0.32 },
    { freqHz: NOTE.C4, durationBeats: 2, gain: 0.35 },
  ],
};

const BOSS_SCORE: BgmScore = {
  scene: 'boss',
  bpm: 118,
  baseGain: 0.05,
  duckedGainRatio: 0.25,
  melody: [
    { freqHz: NOTE.D5, durationBeats: 0.5 },
    { freqHz: NOTE.E5, durationBeats: 0.5 },
    { freqHz: NOTE.G5, durationBeats: 1 },
    { freqHz: NOTE.A5, durationBeats: 1 },
    { freqHz: NOTE.G5, durationBeats: 1 },
    { freqHz: NOTE.E5, durationBeats: 1 },
    { freqHz: NOTE.G5, durationBeats: 1 },
    { freqHz: NOTE.A5, durationBeats: 2 },
    { freqHz: NOTE.G5, durationBeats: 1 },
    { freqHz: NOTE.E5, durationBeats: 1 },
    { freqHz: NOTE.D5, durationBeats: 1 },
    { freqHz: NOTE.E5, durationBeats: 1 },
    { freqHz: NOTE.G5, durationBeats: 1.5 },
    { freqHz: NOTE.E5, durationBeats: 0.5 },
    { freqHz: NOTE.D5, durationBeats: 2 },
  ],
  harmony: [
    { freqHz: NOTE.D4, durationBeats: 2, gain: 0.38 },
    { freqHz: NOTE.A4, durationBeats: 2, gain: 0.28 },
    { freqHz: NOTE.G4, durationBeats: 2, gain: 0.34 },
    { freqHz: NOTE.A4, durationBeats: 2, gain: 0.28 },
    { freqHz: NOTE.B4, durationBeats: 2, gain: 0.28 },
    { freqHz: NOTE.G4, durationBeats: 2, gain: 0.32 },
    { freqHz: NOTE.A4, durationBeats: 2, gain: 0.32 },
    { freqHz: NOTE.D4, durationBeats: 2, gain: 0.38 },
  ],
};

export function getBgmScore(scene: BgmScene): BgmScore {
  switch (scene) {
    case 'home':
      return HOME_SCORE;
    case 'practice':
      return PRACTICE_SCORE;
    case 'boss':
      return BOSS_SCORE;
  }
}

export function resolveBgmScene(
  view: BgmAppView,
  sessionMode?: DomainSessionMode,
): BgmScene | null {
  if (view === 'parent') {
    return null;
  }
  if (view === 'play') {
    return isBossAudioSession(sessionMode) ? 'boss' : 'practice';
  }
  return 'home';
}

export function shouldBgmPlay(params: {
  enabled: boolean;
  scene: BgmScene | null;
  audioOff: boolean;
  documentHidden: boolean;
}): boolean {
  return params.enabled && params.scene !== null && !params.audioOff && !params.documentHidden;
}

export function computeTargetBgmGain(
  baseGain: number,
  duckedGainRatio: number,
  isSpeaking: boolean,
): number {
  const safeBase = Math.max(0, baseGain);
  const safeRatio = Math.min(1, Math.max(0, duckedGainRatio));
  return isSpeaking ? safeBase * safeRatio : safeBase;
}

export function beatDurationSec(bpm: number, beats: number): number {
  if (!Number.isFinite(bpm) || bpm <= 0 || !Number.isFinite(beats) || beats <= 0) {
    return 0;
  }
  return (60 / bpm) * beats;
}
