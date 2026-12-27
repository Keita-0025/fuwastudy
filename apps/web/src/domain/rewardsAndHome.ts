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
