export type DomainSessionMode = 'practice' | 'crown_test' | 'revenge' | 'surprise_mastery';

export type DomainHandwritingGuideMode = 'trace' | 'faint' | 'blank';

export const RAPID_TAP_THRESHOLD_MS = 500;
export const GRACEFUL_RETREAT_MISS_LIMIT = 2;

export interface MissOutcome {
  nextMisses: number;
  shouldRetreat: boolean;
  shouldEnterDiscovery: boolean;
}

export function shouldStartInDiscovery(mode: DomainSessionMode, hasDiscovery: boolean): boolean {
  return mode === 'revenge' && hasDiscovery;
}

export function isTestSessionMode(mode: DomainSessionMode): boolean {
  return mode !== 'practice';
}

export function resolveEffectiveAttemptMode(
  sessionMode: DomainSessionMode,
  discoveryDoneForQuestion: boolean,
): DomainSessionMode {
  if (discoveryDoneForQuestion && sessionMode !== 'practice') {
    return 'revenge';
  }
  return sessionMode;
}

export function isRapidTapBlocked(mode: DomainSessionMode, responseMs: number): boolean {
  return isTestSessionMode(mode) && responseMs < RAPID_TAP_THRESHOLD_MS;
}

export function computeLocalStoneReward(mode: DomainSessionMode): number {
  switch (mode) {
    case 'revenge':
      return 30;
    case 'crown_test':
    case 'surprise_mastery':
      return 50;
    case 'practice':
      return 5;
  }
}

export function evaluateMissOutcome(currentMisses: number, hasDiscovery: boolean): MissOutcome {
  const nextMisses = currentMisses + 1;
  const shouldRetreat = nextMisses >= GRACEFUL_RETREAT_MISS_LIMIT;
  const shouldEnterDiscovery = !shouldRetreat && hasDiscovery;
  return {
    nextMisses,
    shouldRetreat,
    shouldEnterDiscovery,
  };
}

export function resolveHandwritingGuideMode(
  sessionMode: DomainSessionMode,
  discoveryDoneForQuestion: boolean,
  questionGuide?: DomainHandwritingGuideMode,
): DomainHandwritingGuideMode {
  if (isTestSessionMode(sessionMode) || discoveryDoneForQuestion) {
    return 'blank';
  }
  return questionGuide ?? 'trace';
}

export function didUseHandwritingHint(guideMode: DomainHandwritingGuideMode): boolean {
  return guideMode === 'trace';
}

export function getSessionModeLabel(mode: DomainSessionMode): string {
  switch (mode) {
    case 'crown_test':
      return '👑 おうかんチャレンジ（ノーヒント）';
    case 'revenge':
      return '🔥 リベンジ・ミニテスト';
    case 'surprise_mastery':
      return '⭐ ぬきうち マスターかくにん';
    case 'practice':
      return '🌱 れんしゅうタイム';
  }
}

export function getHandwritingGuideBadge(guideMode: DomainHandwritingGuideMode): string {
  switch (guideMode) {
    case 'trace':
      return '✨ なぞって かいてみよう';
    case 'faint':
      return '🌱 うすいガイドで かいてみよう';
    case 'blank':
      return '👑 しろかみ（じぶんで かこう！）';
  }
}

export function computeSessionProgressPct(currentIndex: number, totalQuestions: number): number {
  if (totalQuestions <= 0) {
    return 0;
  }
  return Math.min(100, Math.max(0, ((currentIndex + 1) / totalQuestions) * 100));
}

export function isQuestionAudioDisabled(question: {
  audio_off: boolean;
  allow_audio_read?: boolean;
}): boolean {
  return question.audio_off || question.allow_audio_read === false;
}
