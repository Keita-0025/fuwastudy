import { describe, expect, it } from 'vitest';
import {
  type AdventureUnitNode,
  canStartStageSession,
  computeUnitProgressPct,
  getStageStatusMeta,
  pickDefaultAdventureUnitId,
  sortAdventureUnits,
  summarizeSubjectAdventure,
} from '../domain/adventureMap';
import {
  DEFAULT_AUDIO_PREFERENCES,
  JAPANESE_VOICES,
  computeAudioClipKey,
  isBossAudioSession,
  normalizeSpeakText,
  parseAudioManifest,
  parseAudioPreferences,
  resolveManifestAudioUrl,
  resolveVoicePriority,
  serializeAudioPreferences,
} from '../domain/audioVoice';
import {
  beatDurationSec,
  computeTargetBgmGain,
  getBgmScore,
  resolveBgmScene,
  shouldBgmPlay,
} from '../domain/bgmScore';
import {
  MAX_CHILD_NAME_LENGTH,
  findActiveChild,
  formatLearningDayRule,
  validateChildName,
} from '../domain/childProfiles';
import {
  type CustomAssetRecord,
  MAX_LOCAL_ASSET_BYTES,
  activateLocalMascot,
  moveLocalSticker,
  removeCustomAsset,
  upsertCustomAsset,
  validateLocalAssetMeta,
} from '../domain/customAssetRules';
import {
  CLOCK_ROOM_DISCOVERY_MINUTE_THRESHOLD,
  HIRAGANA_OVERLAY_DISCOVERY_THRESHOLD,
  areAllSentenceBlocksOpened,
  computeAdditionDiscoveryState,
  computeHiraganaOverlayOffsetPx,
  computeSubtractionDiscoveryState,
  isClockRoomDiscovered,
  isHiraganaOverlayDiscovered,
  openSentenceBlock,
  parseMathTenBoxParams,
} from '../domain/discovery';
import {
  MIN_STROKE_POINTS,
  STICKER_MAX_NORM,
  STICKER_MIN_NORM,
  clampNormalizedCoord,
  clampStickerCoord,
  computeClockRoomArcAngles,
  computeDefaultLocalStickerPosition,
  computeHourHandAngleDeg,
  computeMinuteHandAngleDeg,
  isValidStroke,
  normalizeCanvasPoint,
  normalizeStickerPoint,
  polarToCartesian,
} from '../domain/geometry';
import {
  GRACEFUL_RETREAT_MISS_LIMIT,
  RAPID_TAP_THRESHOLD_MS,
  computeLocalStoneReward,
  computeSessionProgressPct,
  didUseHandwritingHint,
  evaluateMissOutcome,
  getHandwritingGuideBadge,
  getSessionModeLabel,
  isQuestionAudioDisabled,
  isRapidTapBlocked,
  isTestSessionMode,
  resolveEffectiveAttemptMode,
  resolveHandwritingGuideMode,
  shouldStartInDiscovery,
} from '../domain/pdcaSession';
import {
  DAILY_PRACTICE_STONE_LIMIT,
  GACHA_PITY_LIMIT,
  computeDailyPracticeStonesRemaining,
  computeDaysUntilWeeklyBonus,
  computeGachaPityRemaining,
  computeLearningMilestoneSummary,
  computeNextTotalLoginMilestone,
  computeParentHoldProgress,
  computeSubjectProgress,
  computeTicketProgressPct,
  countUnreadLetters,
  enqueueUniqueAttempt,
  formatWelcomeBackMessage,
  getHomeMascotSpeech,
  getSubjectLayerBadge,
  partitionCatalogByOwnership,
  removeQueuedAttemptsByIds,
  toggleIdInList,
} from '../domain/rewardsAndHome';

describe('domain/pdcaSession', () => {
  it('detects initial discovery and test session mode accurately', () => {
    expect(shouldStartInDiscovery('revenge', true)).toBe(true);
    expect(shouldStartInDiscovery('revenge', false)).toBe(false);
    expect(shouldStartInDiscovery('practice', true)).toBe(false);
    expect(shouldStartInDiscovery('crown_test', true)).toBe(false);

    expect(isTestSessionMode('practice')).toBe(false);
    expect(isTestSessionMode('crown_test')).toBe(true);
    expect(isTestSessionMode('revenge')).toBe(true);
    expect(isTestSessionMode('surprise_mastery')).toBe(true);
  });

  it('resolves effective attempt mode and rapid-tap boundaries', () => {
    expect(resolveEffectiveAttemptMode('practice', true)).toBe('practice');
    expect(resolveEffectiveAttemptMode('crown_test', false)).toBe('crown_test');
    expect(resolveEffectiveAttemptMode('crown_test', true)).toBe('revenge');
    expect(resolveEffectiveAttemptMode('surprise_mastery', true)).toBe('revenge');

    expect(isRapidTapBlocked('practice', 0)).toBe(false);
    expect(isRapidTapBlocked('practice', RAPID_TAP_THRESHOLD_MS - 1)).toBe(false);
    expect(isRapidTapBlocked('crown_test', RAPID_TAP_THRESHOLD_MS - 1)).toBe(true);
    expect(isRapidTapBlocked('crown_test', RAPID_TAP_THRESHOLD_MS)).toBe(false);
    expect(isRapidTapBlocked('revenge', 499)).toBe(true);
    expect(isRapidTapBlocked('surprise_mastery', 500)).toBe(false);
  });

  it('computes stone rewards, graceful retreat at 2 misses, and handwriting guide rules', () => {
    expect(computeLocalStoneReward('practice')).toBe(5);
    expect(computeLocalStoneReward('revenge')).toBe(30);
    expect(computeLocalStoneReward('crown_test')).toBe(50);
    expect(computeLocalStoneReward('surprise_mastery')).toBe(50);

    expect(evaluateMissOutcome(0, true)).toEqual({
      nextMisses: 1,
      shouldRetreat: false,
      shouldEnterDiscovery: true,
    });
    expect(evaluateMissOutcome(0, false)).toEqual({
      nextMisses: 1,
      shouldRetreat: false,
      shouldEnterDiscovery: false,
    });
    expect(evaluateMissOutcome(GRACEFUL_RETREAT_MISS_LIMIT - 1, true)).toEqual({
      nextMisses: 2,
      shouldRetreat: true,
      shouldEnterDiscovery: false,
    });

    expect(resolveHandwritingGuideMode('practice', false, 'faint')).toBe('faint');
    expect(resolveHandwritingGuideMode('practice', false)).toBe('trace');
    expect(resolveHandwritingGuideMode('practice', true, 'trace')).toBe('blank');
    expect(resolveHandwritingGuideMode('crown_test', false, 'trace')).toBe('blank');

    expect(didUseHandwritingHint('trace')).toBe(true);
    expect(didUseHandwritingHint('faint')).toBe(false);
    expect(didUseHandwritingHint('blank')).toBe(false);
  });

  it('returns labels and clamps session progress percentage', () => {
    expect(getSessionModeLabel('practice')).toContain('れんしゅう');
    expect(getSessionModeLabel('crown_test')).toContain('ノーヒント');
    expect(getSessionModeLabel('revenge')).toContain('リベンジ');
    expect(getSessionModeLabel('surprise_mastery')).toContain('マスター');

    expect(getHandwritingGuideBadge('trace')).toContain('なぞって');
    expect(getHandwritingGuideBadge('faint')).toContain('うすいガイド');
    expect(getHandwritingGuideBadge('blank')).toContain('しろかみ');

    expect(computeSessionProgressPct(0, 0)).toBe(0);
    expect(computeSessionProgressPct(0, 4)).toBe(25);
    expect(computeSessionProgressPct(3, 4)).toBe(100);
    expect(computeSessionProgressPct(10, 4)).toBe(100);
  });
});

describe('domain/discovery', () => {
  it('clamps math ten box parameters and detects subtraction mode', () => {
    expect(parseMathTenBoxParams({}, undefined)).toEqual({
      leftCount: 7,
      rightCount: 3,
      boxCapacity: 10,
      isSubtraction: false,
    });
    expect(
      parseMathTenBoxParams({ left_count: 99, right_count: -4, box_capacity: 2 }, 'sub_remain'),
    ).toEqual({
      leftCount: 10,
      rightCount: 0,
      boxCapacity: 5,
      isSubtraction: true,
    });
    expect(parseMathTenBoxParams({ left_count: Number.NaN }, 'sub_diff')).toEqual({
      leftCount: 7,
      rightCount: 3,
      boxCapacity: 10,
      isSubtraction: true,
    });
  });

  it('enforces subtraction minimum 1 take and tracks remaining berries', () => {
    expect(computeSubtractionDiscoveryState({ leftCount: 5, rightCount: 0 }, 0)).toEqual({
      targetTakes: 1,
      remaining: 5,
      discovered: false,
      canTakeMore: true,
    });
    expect(computeSubtractionDiscoveryState({ leftCount: 5, rightCount: 2 }, 1)).toEqual({
      targetTakes: 2,
      remaining: 4,
      discovered: false,
      canTakeMore: true,
    });
    expect(computeSubtractionDiscoveryState({ leftCount: 5, rightCount: 2 }, 2)).toEqual({
      targetTakes: 2,
      remaining: 3,
      discovered: true,
      canTakeMore: false,
    });
  });

  it('handles addition ten-box and tap-to-count fallback without zero-tap completion', () => {
    expect(
      computeAdditionDiscoveryState({ leftCount: 8, rightCount: 3, boxCapacity: 10 }, 0),
    ).toEqual({
      maxMovable: 2,
      isTapToCountMode: false,
      tapTargets: 8,
      requiredSteps: 2,
      inBox: 8,
      outside: 3,
      discovered: false,
      canAdvance: true,
    });
    expect(
      computeAdditionDiscoveryState({ leftCount: 8, rightCount: 3, boxCapacity: 10 }, 2),
    ).toEqual({
      maxMovable: 2,
      isTapToCountMode: false,
      tapTargets: 8,
      requiredSteps: 2,
      inBox: 10,
      outside: 1,
      discovered: true,
      canAdvance: false,
    });

    const tapModeZero = computeAdditionDiscoveryState(
      { leftCount: 0, rightCount: 0, boxCapacity: 10 },
      0,
    );
    expect(tapModeZero.isTapToCountMode).toBe(true);
    expect(tapModeZero.requiredSteps).toBe(3);
    expect(tapModeZero.discovered).toBe(false);

    const tapModeDone = computeAdditionDiscoveryState(
      { leftCount: 0, rightCount: 0, boxCapacity: 10 },
      3,
    );
    expect(tapModeDone.discovered).toBe(true);
    expect(tapModeDone.outside).toBe(0);
  });

  it('evaluates hiragana overlay, clock room, and sentence blocks thresholds', () => {
    expect(isHiraganaOverlayDiscovered(HIRAGANA_OVERLAY_DISCOVERY_THRESHOLD - 1)).toBe(false);
    expect(isHiraganaOverlayDiscovered(HIRAGANA_OVERLAY_DISCOVERY_THRESHOLD)).toBe(true);
    expect(computeHiraganaOverlayOffsetPx(0)).toBe(62);
    expect(computeHiraganaOverlayOffsetPx(100)).toBe(0);
    expect(computeHiraganaOverlayOffsetPx(150)).toBe(0);

    expect(isClockRoomDiscovered(CLOCK_ROOM_DISCOVERY_MINUTE_THRESHOLD - 1)).toBe(false);
    expect(isClockRoomDiscovered(CLOCK_ROOM_DISCOVERY_MINUTE_THRESHOLD)).toBe(true);

    const step1 = openSentenceBlock([], 'who');
    expect(step1).toEqual(['who']);
    expect(openSentenceBlock(step1, 'who')).toEqual(['who']);
    expect(areAllSentenceBlocksOpened(['who', 'what'], 3)).toBe(false);
    expect(areAllSentenceBlocksOpened(['who', 'what', 'action'], 3)).toBe(true);
    expect(areAllSentenceBlocksOpened([], 0)).toBe(false);
  });
});

describe('domain/customAssetRules', () => {
  it('validates allowed MIME types and exact 5MB boundary', () => {
    expect(validateLocalAssetMeta({ type: 'image/png', size: MAX_LOCAL_ASSET_BYTES })).toBeNull();
    expect(
      validateLocalAssetMeta({ type: 'image/jpeg', size: MAX_LOCAL_ASSET_BYTES + 1 }),
    ).not.toBeNull();
    expect(validateLocalAssetMeta({ type: 'image/webp', size: 1 })).toBeNull();
    expect(validateLocalAssetMeta({ type: 'image/svg+xml', size: 10 })).not.toBeNull();
  });

  it('applies pure add, activate, move, and delete transformations', () => {
    const mascotA: CustomAssetRecord = {
      id: 'm1',
      kind: 'mascot',
      name: 'A',
      dataUrl: 'data:image/png;base64,a',
      active: true,
      createdAt: '2026-01-01T00:00:00Z',
    };
    const sticker1: CustomAssetRecord = {
      id: 's1',
      kind: 'sticker',
      name: 'S1',
      dataUrl: 'data:image/png;base64,s',
      active: false,
      createdAt: '2026-01-01T00:00:00Z',
    };
    const mascotB: CustomAssetRecord = {
      id: 'm2',
      kind: 'mascot',
      name: 'B',
      dataUrl: 'data:image/png;base64,b',
      active: true,
      createdAt: '2026-01-02T00:00:00Z',
    };

    const withBoth = upsertCustomAsset([mascotA, sticker1], mascotB);
    expect(withBoth.map((x) => [x.id, x.active])).toEqual([
      ['m2', true],
      ['m1', false],
      ['s1', false],
    ]);

    const reactivated = activateLocalMascot(withBoth, 'm1');
    expect(reactivated.find((x) => x.id === 'm1')?.active).toBe(true);
    expect(reactivated.find((x) => x.id === 'm2')?.active).toBe(false);

    const moved = moveLocalSticker(reactivated, 's1', 0.4, 0.6);
    expect(moved.find((x) => x.id === 's1')).toMatchObject({ x: 0.4, y: 0.6 });

    const removed = removeCustomAsset(moved, 'm2');
    expect(removed.map((x) => x.id)).toEqual(['m1', 's1']);
  });
});

describe('domain/geometry', () => {
  it('computes clock hand angles, arc angles, and polar coordinates', () => {
    expect(computeHourHandAngleDeg(12, 0)).toBe(-90);
    expect(computeHourHandAngleDeg(3, 0)).toBe(0);
    expect(computeHourHandAngleDeg(3, 30)).toBe(15);
    expect(computeMinuteHandAngleDeg(0)).toBe(-90);
    expect(computeMinuteHandAngleDeg(15)).toBe(0);
    expect(computeClockRoomArcAngles(3)).toEqual({ startDeg: 0, endDeg: 30 });

    const rightPoint = polarToCartesian(100, 100, 0, 50);
    expect(rightPoint.x).toBeCloseTo(150);
    expect(rightPoint.y).toBeCloseTo(100);
  });

  it('clamps handwriting and sticker coordinates and validates stroke point count', () => {
    expect(clampNormalizedCoord(-0.5)).toBe(0);
    expect(clampNormalizedCoord(1.5)).toBe(1);
    expect(normalizeCanvasPoint(250, -10, { left: 100, top: 0, width: 100, height: 100 })).toEqual({
      x: 1,
      y: 0,
    });
    expect(normalizeCanvasPoint(50, 50, { left: 0, top: 0, width: 0, height: 100 })).toEqual({
      x: 0,
      y: 0,
    });

    expect(isValidStroke([{ x: 0, y: 0 }])).toBe(false);
    expect(
      isValidStroke(Array.from({ length: MIN_STROKE_POINTS }, () => ({ x: 0.5, y: 0.5 }))),
    ).toBe(true);

    expect(clampStickerCoord(0)).toBe(STICKER_MIN_NORM);
    expect(clampStickerCoord(1)).toBe(STICKER_MAX_NORM);
    expect(normalizeStickerPoint(0, 200, { left: 0, top: 0, width: 100, height: 100 })).toEqual({
      x: STICKER_MIN_NORM,
      y: STICKER_MAX_NORM,
    });

    expect(computeDefaultLocalStickerPosition(0)).toEqual({ x: 0.2, y: 0.72 });
    expect(computeDefaultLocalStickerPosition(4).x).toBeCloseTo(0.2);
    expect(computeDefaultLocalStickerPosition(4).y).toBeCloseTo(0.5);
  });
});

describe('domain/rewardsAndHome', () => {
  it('computes gacha pity remaining and partitions catalog by ownership', () => {
    expect(computeGachaPityRemaining(0)).toBe(GACHA_PITY_LIMIT);
    expect(computeGachaPityRemaining(9)).toBe(1);
    expect(computeGachaPityRemaining(12)).toBe(1);

    const catalog = [
      { id: 'stk1', category: 'sticker' as const },
      { id: 'acc1', category: 'accessory' as const },
      { id: 'fur1', category: 'furniture' as const },
      { id: 'thm1', category: 'mascot_theme' as const },
      { id: 'un1', category: 'sticker' as const },
    ];
    const partitioned = partitionCatalogByOwnership(catalog, ['stk1', 'acc1', 'fur1', 'thm1']);
    expect(partitioned.ownedStickers.map((x) => x.id)).toEqual(['stk1']);
    expect(partitioned.ownedAccessories.map((x) => x.id)).toEqual(['acc1']);
    expect(partitioned.ownedRoomItems.map((x) => x.id)).toEqual(['fur1', 'thm1']);
    expect(partitioned.unownedItems.map((x) => x.id)).toEqual(['un1']);
  });

  it('computes home room summaries, mascot speech priority, and progress percentages', () => {
    expect(
      countUnreadLetters([
        { unlocked: true, read: false },
        { unlocked: true, read: true },
        { unlocked: false, read: false },
      ]),
    ).toBe(1);

    expect(getHomeMascotSpeech(false, 2)).toContain('ログイン ボーナス');
    expect(getHomeMascotSpeech(true, 2)).toContain('2つう');
    expect(getHomeMascotSpeech(true, 0)).toContain('ぼうけん');

    expect(getSubjectLayerBadge(1)).toContain('どうぐ');
    expect(getSubjectLayerBadge(2)).toContain('よみとり');
    expect(getSubjectLayerBadge(3)).toContain('かんがえる');

    expect(
      computeSubjectProgress(
        [
          { subject_id: 'math', practice_cleared: true, self_mastered: false },
          { subject_id: 'math', practice_cleared: true, self_mastered: true },
          { subject_id: 'reading', practice_cleared: true, self_mastered: true },
        ],
        'math',
      ),
    ).toEqual({ total: 2, cleared: 2, mastered: 1 });

    expect(computeTicketProgressPct(3, 5)).toBe(60);
    expect(computeTicketProgressPct(10, 5)).toBe(100);
    expect(computeTicketProgressPct(1, 0)).toBe(100);

    expect(computeParentHoldProgress(1500, 3000)).toEqual({ pct: 50, completed: false });
    expect(computeParentHoldProgress(3000, 3000)).toEqual({ pct: 100, completed: true });
  });

  it('toggles IDs and deduplicates/removes offline queued attempts', () => {
    expect(toggleIdInList(['a', 'b'], 'c')).toEqual(['a', 'b', 'c']);
    expect(toggleIdInList(['a', 'b'], 'a')).toEqual(['b']);

    const q1 = enqueueUniqueAttempt([], { client_event_id: 'e1' });
    const q2 = enqueueUniqueAttempt(q1, { client_event_id: 'e1' });
    const q3 = enqueueUniqueAttempt(q2, { client_event_id: 'e2' });
    expect(q3).toEqual([{ client_event_id: 'e1' }, { client_event_id: 'e2' }]);
    expect(removeQueuedAttemptsByIds(q3, ['e1'])).toEqual([{ client_event_id: 'e2' }]);
    expect(removeQueuedAttemptsByIds(q3, [])).toEqual(q3);
  });

  it('computes next cumulative login milestones across fixed and repeating 100-day boundaries', () => {
    expect(computeNextTotalLoginMilestone(0)).toEqual({
      targetDays: 5,
      remainingDays: 5,
      rewardStones: 20,
      rewardTickets: 0,
    });
    expect(computeNextTotalLoginMilestone(4)).toEqual({
      targetDays: 5,
      remainingDays: 1,
      rewardStones: 20,
      rewardTickets: 0,
    });
    expect(computeNextTotalLoginMilestone(5)).toEqual({
      targetDays: 10,
      remainingDays: 5,
      rewardStones: 30,
      rewardTickets: 0,
    });
    expect(computeNextTotalLoginMilestone(50)).toEqual({
      targetDays: 100,
      remainingDays: 50,
      rewardStones: 100,
      rewardTickets: 1,
    });
    expect(computeNextTotalLoginMilestone(100)).toEqual({
      targetDays: 200,
      remainingDays: 100,
      rewardStones: 100,
      rewardTickets: 1,
    });
    expect(computeNextTotalLoginMilestone(250)).toEqual({
      targetDays: 300,
      remainingDays: 50,
      rewardStones: 100,
      rewardTickets: 1,
    });
  });

  it('computes 7-day weekly bonus countdown, learning milestone rates, welcome-back copy, and daily practice cap', () => {
    expect(computeDaysUntilWeeklyBonus(0)).toEqual({
      remainingDays: 7,
      nextTargetStreak: 7,
      cycleProgress: 0,
      isWeeklyMilestoneHit: false,
    });
    expect(computeDaysUntilWeeklyBonus(6)).toEqual({
      remainingDays: 1,
      nextTargetStreak: 7,
      cycleProgress: 6,
      isWeeklyMilestoneHit: false,
    });
    expect(computeDaysUntilWeeklyBonus(7)).toEqual({
      remainingDays: 7,
      nextTargetStreak: 14,
      cycleProgress: 7,
      isWeeklyMilestoneHit: true,
    });
    expect(computeDaysUntilWeeklyBonus(14)).toEqual({
      remainingDays: 7,
      nextTargetStreak: 21,
      cycleProgress: 7,
      isWeeklyMilestoneHit: true,
    });

    expect(
      computeLearningMilestoneSummary([
        { category: 'mastered_skills', claimed: true },
        { category: 'mastered_skills', claimed: false },
        { category: 'crown_tests', claimed: true },
        { category: 'revenge_successes', claimed: false },
      ]),
    ).toEqual({
      total: 4,
      claimed: 2,
      completionPct: 50,
      byCategory: {
        mastered_skills: { total: 2, claimed: 1, completionPct: 50 },
        crown_tests: { total: 1, claimed: 1, completionPct: 100 },
        revenge_successes: { total: 1, claimed: 0, completionPct: 0 },
      },
    });
    expect(computeLearningMilestoneSummary([]).completionPct).toBe(0);

    expect(formatWelcomeBackMessage(12)).toBe(
      'おかえり！また きょうから 1にちめ スタート♪（るいけい12にち は そのまま のこってるよ！）',
    );
    expect(computeDailyPracticeStonesRemaining(10, DAILY_PRACTICE_STONE_LIMIT)).toEqual({
      earned: 10,
      limit: 15,
      remaining: 5,
      capReached: false,
    });
    expect(computeDailyPracticeStonesRemaining(20, DAILY_PRACTICE_STONE_LIMIT)).toEqual({
      earned: 15,
      limit: 15,
      remaining: 0,
      capReached: true,
    });

    expect(computeNextTotalLoginMilestone(Number.NaN).targetDays).toBe(5);
    expect(computeNextTotalLoginMilestone(-3).remainingDays).toBe(5);
    expect(computeDaysUntilWeeklyBonus(Number.NaN).remainingDays).toBe(7);
    expect(computeDaysUntilWeeklyBonus(Number.POSITIVE_INFINITY).remainingDays).toBe(7);
    expect(formatWelcomeBackMessage(Number.NaN)).toContain('るいけい1にち');
    expect(computeDailyPracticeStonesRemaining(Number.NaN, DAILY_PRACTICE_STONE_LIMIT)).toEqual({
      earned: 0,
      limit: 15,
      remaining: 15,
      capReached: false,
    });
  });
});

describe('domain/childProfiles', () => {
  it('validates child names at empty, trimmed, exact limit, and over-limit boundaries', () => {
    expect(validateChildName('   ').valid).toBe(false);
    expect(validateChildName('  そうた  ')).toEqual({
      valid: true,
      trimmed: 'そうた',
      error: null,
    });
    expect(validateChildName('あ'.repeat(MAX_CHILD_NAME_LENGTH)).valid).toBe(true);
    expect(validateChildName('あ'.repeat(MAX_CHILD_NAME_LENGTH + 1)).valid).toBe(false);
  });

  it('formats learning day rollover schedule with safe defaults and resolves active child', () => {
    expect(formatLearningDayRule('Asia/Tokyo', 4)).toBe('Asia/Tokyo（4:00 日付切替）');
    expect(formatLearningDayRule('', 99)).toBe('Asia/Tokyo（4:00 日付切替）');
    expect(formatLearningDayRule('America/New_York', 0)).toBe('America/New_York（0:00 日付切替）');

    const list = [
      {
        id: 'c1',
        family_id: 'f1',
        name: 'ひまり',
        theme_id: 'sky' as const,
        started_at: '2026-12-01T00:00:00Z',
        created_at: '2026-12-01T00:00:00Z',
      },
      {
        id: 'c2',
        family_id: 'f1',
        name: 'そうた',
        theme_id: 'lavender' as const,
        started_at: '2026-12-02T00:00:00Z',
        created_at: '2026-12-02T00:00:00Z',
      },
    ];
    expect(findActiveChild(list, 'c2')?.name).toBe('そうた');
    expect(findActiveChild(list, 'unknown')?.id).toBe('c1');
    expect(findActiveChild([], 'c1')).toBeUndefined();
  });
});

describe('domain/adventureMap and silent audio guard', () => {
  it('evaluates isQuestionAudioDisabled across audio_off and allow_audio_read combinations', () => {
    expect(isQuestionAudioDisabled({ audio_off: true, allow_audio_read: true })).toBe(true);
    expect(isQuestionAudioDisabled({ audio_off: false, allow_audio_read: false })).toBe(true);
    expect(isQuestionAudioDisabled({ audio_off: false, allow_audio_read: true })).toBe(false);
    expect(isQuestionAudioDisabled({ audio_off: false })).toBe(false);
  });

  it('sorts units, picks active stage, computes progress, and checks playability', () => {
    const u3: AdventureUnitNode = {
      id: 'math-u3',
      subject_id: 'math',
      title: 'ひきざん',
      order: 3,
      crown_test_ready: false,
      unlocked: false,
      boss_cleared: false,
      cleared_count: 0,
      mastered_count: 0,
      total_count: 4,
      stage_status: 'locked',
    };
    const u1: AdventureUnitNode = {
      id: 'math-u1',
      subject_id: 'math',
      title: '10までのかず',
      order: 1,
      crown_test_ready: true,
      unlocked: true,
      boss_cleared: true,
      cleared_count: 5,
      mastered_count: 5,
      total_count: 5,
      stage_status: 'mastered',
    };
    const u2: AdventureUnitNode = {
      id: 'math-u2',
      subject_id: 'math',
      title: 'たしざん',
      order: 2,
      crown_test_ready: true,
      unlocked: true,
      boss_cleared: false,
      cleared_count: 3,
      mastered_count: 0,
      total_count: 5,
      stage_status: 'boss_ready',
    };
    const units: AdventureUnitNode[] = [u3, u1, u2];

    const sorted = sortAdventureUnits(units);
    expect(sorted.map((u) => u.id)).toEqual(['math-u1', 'math-u2', 'math-u3']);
    expect(pickDefaultAdventureUnitId(units)).toBe('math-u2');
    expect(canStartStageSession({ unlocked: true, stage_status: 'boss_ready' })).toBe(true);
    expect(canStartStageSession({ unlocked: false, stage_status: 'locked' })).toBe(false);
    expect(canStartStageSession({ unlocked: true, stage_status: 'locked' })).toBe(false);

    expect(computeUnitProgressPct(3, 5)).toBe(60);
    expect(computeUnitProgressPct(10, 5)).toBe(100);
    expect(computeUnitProgressPct(-1, 5)).toBe(0);
    expect(computeUnitProgressPct(1, 0)).toBe(0);

    expect(summarizeSubjectAdventure(units)).toEqual({
      totalStages: 3,
      unlockedStages: 2,
      bossClearedStages: 1,
      masteredStages: 1,
      activeStageTitle: 'たしざん',
    });

    expect(getStageStatusMeta('locked').canPlay).toBe(false);
    expect(getStageStatusMeta('boss_ready').highlightBoss).toBe(true);
    expect(getStageStatusMeta('cleared').icon).toBe('🌟');
    expect(getStageStatusMeta('mastered').badge).toContain('マスター');
    expect(getStageStatusMeta('active').canPlay).toBe(true);

    expect(
      pickDefaultAdventureUnitId([
        { ...u3, unlocked: false, stage_status: 'locked' },
        { ...u1, unlocked: false, stage_status: 'locked' },
      ]),
    ).toBeUndefined();
    expect(
      pickDefaultAdventureUnitId([
        { ...u1, order: 1, unlocked: true, boss_cleared: true, stage_status: 'cleared' },
        { ...u2, order: 2, unlocked: true, boss_cleared: true, stage_status: 'mastered' },
      ]),
    ).toBe('math-u2');
  });
});

describe('domain/audioVoice shared Go/TS vectors and voice routing', () => {
  it('matches Go AudioClipKey shared vectors identically across whitespace and languages', () => {
    const sharedVectors: Array<{
      lang: 'ja-JP' | 'en-US';
      text: string;
      wantNorm: string;
      wantKey: string;
    }> = [
      {
        lang: 'ja-JP',
        text: 'あ！ありの「あ」はどれかな？',
        wantNorm: 'あ！ありの「あ」はどれかな？',
        wantKey: '7c17ae7f876906d0',
      },
      {
        lang: 'ja-JP',
        text: '  あ！ あり　の 「あ」 は\tどれ かな？ \n',
        wantNorm: 'あ！ありの「あ」はどれかな？',
        wantKey: '7c17ae7f876906d0',
      },
      {
        lang: 'ja-JP',
        text: 'すごいよ！せいかい！',
        wantNorm: 'すごいよ！せいかい！',
        wantKey: '932907eddd917315',
      },
      {
        lang: 'ja-JP',
        text: 'あ！ありの「あ」はどれかな？ すごいよ！せいかい！',
        wantNorm: 'あ！ありの「あ」はどれかな？すごいよ！せいかい！',
        wantKey: 'c3ecfe26f5ac3cc2',
      },
      {
        lang: 'en-US',
        text: '  A!  Apple\tstarts　with  A!  ',
        wantNorm: 'A! Apple starts with A!',
        wantKey: '72fc3fc2e71a8e67',
      },
      {
        lang: 'en-US',
        text: 'Awesome! Great job!',
        wantNorm: 'Awesome! Great job!',
        wantKey: 'c2836d071d41c026',
      },
      {
        lang: 'ja-JP',
        text: '  \t\n　 ',
        wantNorm: '',
        wantKey: '',
      },
    ];

    for (const v of sharedVectors) {
      expect(normalizeSpeakText(v.lang, v.text)).toBe(v.wantNorm);
      expect(computeAudioClipKey(v.lang, v.text)).toBe(v.wantKey);
    }
  });

  it('resolves voice priorities and manifest URLs for practice and boss modes', () => {
    expect(isBossAudioSession('practice')).toBe(false);
    expect(isBossAudioSession('crown_test')).toBe(true);
    expect(isBossAudioSession('revenge')).toBe(true);
    expect(isBossAudioSession('surprise_mastery')).toBe(true);

    expect(
      resolveVoicePriority({
        lang: 'ja-JP',
        jaVoice: 'hau',
        bossClearVoice: true,
        sessionMode: 'practice',
      }),
    ).toEqual(['hau', 'woman_clear']);

    expect(
      resolveVoicePriority({
        lang: 'ja-JP',
        jaVoice: 'hau',
        bossClearVoice: true,
        sessionMode: 'crown_test',
      }),
    ).toEqual(['woman_clear', 'hau']);

    expect(
      resolveVoicePriority({
        lang: 'ja-JP',
        jaVoice: 'woman_clear',
        bossClearVoice: true,
        sessionMode: 'revenge',
      }),
    ).toEqual(['woman_clear']);

    expect(
      resolveVoicePriority({
        lang: 'en-US',
        jaVoice: 'hau',
        bossClearVoice: true,
        sessionMode: 'practice',
      }),
    ).toEqual(['en_leda', 'en_clear']);

    expect(
      resolveVoicePriority({
        lang: 'en-US',
        jaVoice: 'hau',
        bossClearVoice: true,
        sessionMode: 'surprise_mastery',
      }),
    ).toEqual(['en_clear', 'en_leda']);

    const key = computeAudioClipKey('ja-JP', 'すごいよ！せいかい！');
    const manifest = parseAudioManifest({
      version: 1,
      clips: {
        hau: [key],
        woman_clear: [key],
      },
    });
    expect(
      resolveManifestAudioUrl({
        lang: 'ja-JP',
        text: 'すごいよ！ せいかい！',
        manifest,
        jaVoice: 'hau',
        bossClearVoice: true,
        sessionMode: 'crown_test',
      }),
    ).toBe(`/content/audio/woman_clear/${key}.mp3`);

    expect(
      resolveManifestAudioUrl({
        lang: 'ja-JP',
        text: 'すごいよ！ せいかい！',
        manifest,
        jaVoice: 'hau',
        bossClearVoice: true,
        sessionMode: 'crown_test',
        excludeUrls: new Set([`/content/audio/woman_clear/${key}.mp3`]),
      }),
    ).toBe(`/content/audio/hau/${key}.mp3`);

    expect(
      resolveManifestAudioUrl({
        lang: 'ja-JP',
        text: 'みとうろくのぶん',
        manifest,
        jaVoice: 'hau',
        bossClearVoice: true,
        sessionMode: 'practice',
      }),
    ).toBeNull();
  });

  it('parses preferences safely with defaults and keeps user-facing labels free of technical names', () => {
    expect(parseAudioPreferences(null)).toEqual(DEFAULT_AUDIO_PREFERENCES);
    expect(parseAudioPreferences('{invalid')).toEqual(DEFAULT_AUDIO_PREFERENCES);
    expect(
      parseAudioPreferences(JSON.stringify({ jaVoice: 'unknown', bossClearVoice: false })),
    ).toEqual({
      jaVoice: 'hau',
      bossClearVoice: false,
      bgmEnabled: true,
    });

    const roundTrip = parseAudioPreferences(
      serializeAudioPreferences({ jaVoice: 'zundamon', bossClearVoice: false, bgmEnabled: false }),
    );
    expect(roundTrip).toEqual({ jaVoice: 'zundamon', bossClearVoice: false, bgmEnabled: false });

    for (const v of JAPANESE_VOICES) {
      const text = `${v.label} ${v.description}`;
      expect(text).not.toMatch(/VOICEVOX|Google|Neural2|TTS|Chirp/i);
    }
  });
});

describe('domain/bgmScore scene routing, ducking, and playback rules', () => {
  it('routes scenes, computes ducked gain, and enforces pause boundaries', () => {
    expect(resolveBgmScene('home')).toBe('home');
    expect(resolveBgmScene('gacha')).toBe('home');
    expect(resolveBgmScene('letters')).toBe('home');
    expect(resolveBgmScene('parent')).toBeNull();
    expect(resolveBgmScene('play', 'practice')).toBe('practice');
    expect(resolveBgmScene('play', 'crown_test')).toBe('boss');
    expect(resolveBgmScene('play', 'revenge')).toBe('boss');
    expect(resolveBgmScene('play', 'surprise_mastery')).toBe('boss');

    expect(
      shouldBgmPlay({ enabled: true, scene: 'home', audioOff: false, documentHidden: false }),
    ).toBe(true);
    expect(
      shouldBgmPlay({ enabled: false, scene: 'home', audioOff: false, documentHidden: false }),
    ).toBe(false);
    expect(
      shouldBgmPlay({ enabled: true, scene: null, audioOff: false, documentHidden: false }),
    ).toBe(false);
    expect(
      shouldBgmPlay({ enabled: true, scene: 'practice', audioOff: true, documentHidden: false }),
    ).toBe(false);
    expect(
      shouldBgmPlay({ enabled: true, scene: 'boss', audioOff: false, documentHidden: true }),
    ).toBe(false);

    expect(computeTargetBgmGain(0.05, 0.25, false)).toBeCloseTo(0.05, 6);
    expect(computeTargetBgmGain(0.05, 0.25, true)).toBeCloseTo(0.0125, 6);
    expect(beatDurationSec(120, 1)).toBeCloseTo(0.5, 6);
    expect(beatDurationSec(0, 1)).toBe(0);

    for (const scene of ['home', 'practice', 'boss'] as const) {
      const score = getBgmScore(scene);
      expect(score.bpm).toBeGreaterThan(0);
      expect(score.melody.length).toBeGreaterThan(0);
      expect(score.harmony.length).toBeGreaterThan(0);
      const melodyBeats = score.melody.reduce((sum, n) => sum + n.durationBeats, 0);
      const harmonyBeats = score.harmony.reduce((sum, n) => sum + n.durationBeats, 0);
      expect(melodyBeats).toBeCloseTo(harmonyBeats, 6);
    }
  });
});
