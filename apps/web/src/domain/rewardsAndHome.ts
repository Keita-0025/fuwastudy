export const GACHA_PITY_LIMIT = 10;
export const PARENT_HOLD_DURATION_MS = 3000;

export interface CatalogItemSummary {
  id: string;
  category: 'sticker' | 'accessory' | 'furniture' | 'mascot_theme';
}

export interface LetterStatusSummary {
  unlocked: boolean;
  read: boolean;
}

export interface SkillProgressSummary {
  subject_id: string;
  practice_cleared: boolean;
  self_mastered: boolean;
}

export function computeGachaPityRemaining(pityCounter: number): number {
  return Math.max(1, GACHA_PITY_LIMIT - pityCounter);
}

export function partitionCatalogByOwnership<T extends CatalogItemSummary>(
  catalog: readonly T[],
  ownedItemIds: readonly string[],
): {
  ownedStickers: T[];
  ownedAccessories: T[];
  ownedRoomItems: T[];
  unownedItems: T[];
} {
  const ownedSet = new Set(ownedItemIds);
  const ownedStickers: T[] = [];
  const ownedAccessories: T[] = [];
  const ownedRoomItems: T[] = [];
  const unownedItems: T[] = [];

  for (const item of catalog) {
    if (!ownedSet.has(item.id)) {
      unownedItems.push(item);
      continue;
    }
    if (item.category === 'sticker') {
      ownedStickers.push(item);
    } else if (item.category === 'accessory') {
      ownedAccessories.push(item);
    } else {
      ownedRoomItems.push(item);
    }
  }

  return {
    ownedStickers,
    ownedAccessories,
    ownedRoomItems,
    unownedItems,
  };
}

export function countUnreadLetters(letters: readonly LetterStatusSummary[]): number {
  return letters.filter((letter) => letter.unlocked && !letter.read).length;
}

export function getHomeMascotSpeech(claimedToday: boolean, unreadLetters: number): string {
  if (!claimedToday) {
    return '🎁 きょうの ログイン ボーナスが とどいてるよ！';
  }
  if (unreadLetters > 0) {
    return `💌 ひみつの てがみが ${unreadLetters}つう とどいてるよ！`;
  }
  return 'きょうは どの ぼうけんに いこうかな？';
}

export function getSubjectLayerBadge(layerDefault: 1 | 2 | 3): string {
  switch (layerDefault) {
    case 1:
      return '🛠️ どうぐ';
    case 2:
      return '📖 よみとり';
    case 3:
      return '💡 かんがえる';
  }
}

export function computeSubjectProgress(
  skills: readonly SkillProgressSummary[],
  subjectId: string,
): { total: number; cleared: number; mastered: number } {
  let total = 0;
  let cleared = 0;
  let mastered = 0;
  for (const skill of skills) {
    if (skill.subject_id !== subjectId) {
      continue;
    }
    total += 1;
    if (skill.practice_cleared) {
      cleared += 1;
    }
    if (skill.self_mastered) {
      mastered += 1;
    }
  }
  return { total, cleared, mastered };
}

export function computeTicketProgressPct(currentCrowns: number, requiredCrowns: number): number {
  const denominator = Math.max(1, requiredCrowns);
  return Math.min(100, Math.max(0, Math.round((currentCrowns / denominator) * 100)));
}

export function computeParentHoldProgress(
  elapsedMs: number,
  durationMs = PARENT_HOLD_DURATION_MS,
): { pct: number; completed: boolean } {
  const safeDuration = Math.max(1, durationMs);
  const clampedElapsed = Math.max(0, elapsedMs);
  return {
    pct: Math.min(100, (clampedElapsed / safeDuration) * 100),
    completed: clampedElapsed >= safeDuration,
  };
}

export function toggleIdInList(ids: readonly string[], targetId: string): string[] {
  if (ids.includes(targetId)) {
    return ids.filter((id) => id !== targetId);
  }
  return [...ids, targetId];
}

export function enqueueUniqueAttempt<T extends { client_event_id: string }>(
  queue: readonly T[],
  attempt: T,
): T[] {
  if (queue.some((item) => item.client_event_id === attempt.client_event_id)) {
    return [...queue];
  }
  return [...queue, attempt];
}

export function removeQueuedAttemptsByIds<T extends { client_event_id: string }>(
  queue: readonly T[],
  clientEventIds: readonly string[],
): T[] {
  if (clientEventIds.length === 0) {
    return [...queue];
  }
  const idSet = new Set(clientEventIds);
  return queue.filter((item) => !idSet.has(item.client_event_id));
}

export const WEEKLY_STREAK_INTERVAL = 7;
export const DAILY_PRACTICE_STONE_LIMIT = 15;
export const SHARD_EXCHANGE_TICKET_COST = 10;
export const SHARD_EXCHANGE_TICKET_ID = 'gacha_ticket';

const FIXED_TOTAL_LOGIN_MILESTONES: ReadonlyArray<{
  days: number;
  stones: number;
  tickets: number;
}> = [
  { days: 5, stones: 20, tickets: 0 },
  { days: 10, stones: 30, tickets: 0 },
  { days: 20, stones: 40, tickets: 0 },
  { days: 30, stones: 50, tickets: 0 },
  { days: 50, stones: 80, tickets: 0 },
  { days: 100, stones: 100, tickets: 1 },
];

export interface NextTotalLoginMilestone {
  targetDays: number;
  remainingDays: number;
  rewardStones: number;
  rewardTickets: number;
}

function normalizeNonNegativeInt(value: number): number {
  if (!Number.isFinite(value)) {
    return 0;
  }
  return Math.max(0, Math.floor(value));
}

export function computeNextTotalLoginMilestone(totalLoginDays: number): NextTotalLoginMilestone {
  const safeDays = normalizeNonNegativeInt(totalLoginDays);
  for (const milestone of FIXED_TOTAL_LOGIN_MILESTONES) {
    if (safeDays < milestone.days) {
      return {
        targetDays: milestone.days,
        remainingDays: milestone.days - safeDays,
        rewardStones: milestone.stones,
        rewardTickets: milestone.tickets,
      };
    }
  }
  const nextHundred = (Math.floor(safeDays / 100) + 1) * 100;
  return {
    targetDays: nextHundred,
    remainingDays: nextHundred - safeDays,
    rewardStones: 100,
    rewardTickets: 1,
  };
}

export interface WeeklyStreakCountdown {
  remainingDays: number;
  nextTargetStreak: number;
  cycleProgress: number;
  isWeeklyMilestoneHit: boolean;
}

export function computeDaysUntilWeeklyBonus(loginStreak: number): WeeklyStreakCountdown {
  const safeStreak = normalizeNonNegativeInt(loginStreak);
  if (safeStreak === 0) {
    return {
      remainingDays: WEEKLY_STREAK_INTERVAL,
      nextTargetStreak: WEEKLY_STREAK_INTERVAL,
      cycleProgress: 0,
      isWeeklyMilestoneHit: false,
    };
  }
  const mod = safeStreak % WEEKLY_STREAK_INTERVAL;
  if (mod === 0) {
    return {
      remainingDays: WEEKLY_STREAK_INTERVAL,
      nextTargetStreak: safeStreak + WEEKLY_STREAK_INTERVAL,
      cycleProgress: WEEKLY_STREAK_INTERVAL,
      isWeeklyMilestoneHit: true,
    };
  }
  const remaining = WEEKLY_STREAK_INTERVAL - mod;
  return {
    remainingDays: remaining,
    nextTargetStreak: safeStreak + remaining,
    cycleProgress: mod,
    isWeeklyMilestoneHit: false,
  };
}

export interface LearningMilestoneSummaryItem {
  category: 'mastered_skills' | 'crown_tests' | 'revenge_successes';
  claimed: boolean;
}

export interface CategoryMilestoneSummary {
  total: number;
  claimed: number;
  completionPct: number;
}

export interface LearningMilestoneSummary {
  total: number;
  claimed: number;
  completionPct: number;
  byCategory: {
    mastered_skills: CategoryMilestoneSummary;
    crown_tests: CategoryMilestoneSummary;
    revenge_successes: CategoryMilestoneSummary;
  };
}

function summarizeMilestoneSlice(
  items: readonly LearningMilestoneSummaryItem[],
): CategoryMilestoneSummary {
  const total = items.length;
  const claimed = items.filter((item) => item.claimed).length;
  const completionPct = total === 0 ? 0 : Math.round((claimed / total) * 100);
  return { total, claimed, completionPct };
}

export function computeLearningMilestoneSummary(
  milestones: readonly LearningMilestoneSummaryItem[],
): LearningMilestoneSummary {
  const overall = summarizeMilestoneSlice(milestones);
  return {
    ...overall,
    byCategory: {
      mastered_skills: summarizeMilestoneSlice(
        milestones.filter((m) => m.category === 'mastered_skills'),
      ),
      crown_tests: summarizeMilestoneSlice(milestones.filter((m) => m.category === 'crown_tests')),
      revenge_successes: summarizeMilestoneSlice(
        milestones.filter((m) => m.category === 'revenge_successes'),
      ),
    },
  };
}

export function formatWelcomeBackMessage(totalLoginDays: number): string {
  const safeDays = Math.max(1, normalizeNonNegativeInt(totalLoginDays));
  return `おかえり！また きょうから 1にちめ スタート♪（るいけい${safeDays}にち は そのまま のこってるよ！）`;
}

export function computeDailyPracticeStonesRemaining(
  earned: number,
  limit = DAILY_PRACTICE_STONE_LIMIT,
): { earned: number; limit: number; remaining: number; capReached: boolean } {
  const safeLimit = normalizeNonNegativeInt(limit);
  const safeEarned = Math.min(safeLimit, normalizeNonNegativeInt(earned));
  const remaining = Math.max(0, safeLimit - safeEarned);
  return {
    earned: safeEarned,
    limit: safeLimit,
    remaining,
    capReached: remaining === 0,
  };
}
