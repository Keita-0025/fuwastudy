export type DomainStageStatus = 'locked' | 'active' | 'boss_ready' | 'cleared' | 'mastered';

export interface AdventureUnitNode {
  id: string;
  subject_id: string;
  title: string;
  order: number;
  crown_test_ready: boolean;
  unlocked: boolean;
  boss_cleared: boolean;
  cleared_count: number;
  mastered_count: number;
  total_count: number;
  stage_status: DomainStageStatus;
}

export interface StageStatusMeta {
  icon: string;
  badge: string;
  hint: string;
  canPlay: boolean;
  highlightBoss: boolean;
}

export interface SubjectAdventureSummary {
  totalStages: number;
  unlockedStages: number;
  bossClearedStages: number;
  masteredStages: number;
  activeStageTitle: string;
}

export function sortAdventureUnits<T extends Pick<AdventureUnitNode, 'order' | 'id'>>(
  units: readonly T[],
): T[] {
  return [...units].sort((a, b) => a.order - b.order || a.id.localeCompare(b.id));
}

export function canStartStageSession(
  unit: Pick<AdventureUnitNode, 'unlocked' | 'stage_status'>,
): boolean {
  return unit.unlocked && unit.stage_status !== 'locked';
}

export function pickDefaultAdventureUnitId(
  units: readonly AdventureUnitNode[],
): string | undefined {
  const sorted = sortAdventureUnits(units);
  const nextPending = sorted.find((u) => canStartStageSession(u) && !u.boss_cleared);
  if (nextPending) {
    return nextPending.id;
  }
  const unlocked = sorted.filter((u) => canStartStageSession(u));
  return unlocked[unlocked.length - 1]?.id;
}

export function computeUnitProgressPct(clearedCount: number, totalCount: number): number {
  if (!Number.isFinite(clearedCount) || !Number.isFinite(totalCount) || totalCount <= 0) {
    return 0;
  }
  const clamped = Math.max(0, Math.min(totalCount, clearedCount));
  return Math.round((clamped / totalCount) * 100);
}

export function summarizeSubjectAdventure(
  units: readonly AdventureUnitNode[],
): SubjectAdventureSummary {
  const sorted = sortAdventureUnits(units);
  let unlockedStages = 0;
  let bossClearedStages = 0;
  let masteredStages = 0;

  for (const unit of sorted) {
    if (canStartStageSession(unit)) {
      unlockedStages += 1;
    }
    if (unit.boss_cleared) {
      bossClearedStages += 1;
    }
    if (unit.stage_status === 'mastered') {
      masteredStages += 1;
    }
  }

  const activeId = pickDefaultAdventureUnitId(sorted);
  const activeStage = sorted.find((u) => u.id === activeId);

  return {
    totalStages: sorted.length,
    unlockedStages,
    bossClearedStages,
    masteredStages,
    activeStageTitle: activeStage?.title ?? '',
  };
}

export function getStageStatusMeta(status: DomainStageStatus): StageStatusMeta {
  switch (status) {
    case 'locked':
      return {
        icon: '🔒',
        badge: '🔒 ロックちゅう',
        hint: 'まえの ステージの 👑ボスせん を クリアすると ひらくよ！',
        canPlay: false,
        highlightBoss: false,
      };
    case 'active':
      return {
        icon: '🌱',
        badge: '🌱 ぼうけんちゅう',
        hint: 'れんしゅうして 👑ボスせん に ちょうせんしよう！',
        canPlay: true,
        highlightBoss: false,
      };
    case 'boss_ready':
      return {
        icon: '👑',
        badge: '👑 ボスせん OK！',
        hint: 'じゅんび ばっちり！👑ボスせん を クリアして つぎの ステージを ひらこう！',
        canPlay: true,
        highlightBoss: true,
      };
    case 'cleared':
      return {
        icon: '🌟',
        badge: '🌟 ボス クリア！',
        hint: 'つぎの ステージが ひらいたよ！ぬきうちで 🏆マスターをめざそう！',
        canPlay: true,
        highlightBoss: false,
      };
    case 'mastered':
      return {
        icon: '🏆',
        badge: '🏆 マスター！',
        hint: 'この ステージは かんぺき！きらきら チャンピオン！',
        canPlay: true,
        highlightBoss: false,
      };
  }
}
