export const HIRAGANA_OVERLAY_DISCOVERY_THRESHOLD = 75;
export const CLOCK_ROOM_DISCOVERY_MINUTE_THRESHOLD = 30;
export const HIRAGANA_OVERLAY_MAX_OFFSET_PX = 62;

export interface MathTenBoxParams {
  leftCount: number;
  rightCount: number;
  boxCapacity: number;
  isSubtraction: boolean;
}

export interface SubtractionDiscoveryState {
  targetTakes: number;
  remaining: number;
  discovered: boolean;
  canTakeMore: boolean;
}

export interface AdditionDiscoveryState {
  maxMovable: number;
  isTapToCountMode: boolean;
  tapTargets: number;
  requiredSteps: number;
  inBox: number;
  outside: number;
  discovered: boolean;
  canAdvance: boolean;
}

function toFiniteNumber(value: unknown, fallback: number): number {
  const num = Number(value);
  return Number.isFinite(num) ? num : fallback;
}

export function parseMathTenBoxParams(
  data: Record<string, unknown>,
  difficultyTag?: string,
): MathTenBoxParams {
  const isSubtraction = difficultyTag === 'sub_remain' || difficultyTag === 'sub_diff';
  const leftCount = Math.min(10, Math.max(0, toFiniteNumber(data.left_count ?? 7, 7)));
  const rightCount = Math.min(10, Math.max(0, toFiniteNumber(data.right_count ?? 3, 3)));
  const boxCapacity = Math.max(5, toFiniteNumber(data.box_capacity ?? 10, 10));
  return {
    leftCount,
    rightCount,
    boxCapacity,
    isSubtraction,
  };
}

export function computeSubtractionDiscoveryState(
  params: Pick<MathTenBoxParams, 'leftCount' | 'rightCount'>,
  steps: number,
): SubtractionDiscoveryState {
  const targetTakes = Math.max(1, Math.min(params.leftCount, params.rightCount));
  const clampedSteps = Math.min(targetTakes, Math.max(0, steps));
  const remaining = Math.max(0, params.leftCount - clampedSteps);
  const discovered = clampedSteps >= targetTakes;
  return {
    targetTakes,
    remaining,
    discovered,
    canTakeMore: clampedSteps < targetTakes,
  };
}

export function computeAdditionDiscoveryState(
  params: Pick<MathTenBoxParams, 'leftCount' | 'rightCount' | 'boxCapacity'>,
  steps: number,
): AdditionDiscoveryState {
  const maxMovable = Math.min(
    params.rightCount,
    Math.max(0, params.boxCapacity - params.leftCount),
  );
  const isTapToCountMode = maxMovable === 0;
  const tapTargets = Math.max(1, params.leftCount || 3);
  const requiredSteps = isTapToCountMode ? tapTargets : maxMovable;
  const clampedSteps = Math.min(requiredSteps, Math.max(0, steps));
  const inBox = isTapToCountMode
    ? Math.min(params.leftCount, clampedSteps)
    : params.leftCount + clampedSteps;
  const outside = isTapToCountMode
    ? Math.max(0, tapTargets - clampedSteps)
    : Math.max(0, params.rightCount - clampedSteps);
  const discovered = clampedSteps >= requiredSteps;
  return {
    maxMovable,
    isTapToCountMode,
    tapTargets,
    requiredSteps,
    inBox,
    outside,
    discovered,
    canAdvance: clampedSteps < requiredSteps,
  };
}

export function isHiraganaOverlayDiscovered(overlapPercent: number): boolean {
  return overlapPercent >= HIRAGANA_OVERLAY_DISCOVERY_THRESHOLD;
}

export function computeHiraganaOverlayOffsetPx(overlapPercent: number): number {
  const clamped = Math.min(100, Math.max(0, overlapPercent));
  return ((100 - clamped) / 100) * HIRAGANA_OVERLAY_MAX_OFFSET_PX;
}

export function isClockRoomDiscovered(minute: number): boolean {
  return minute >= CLOCK_ROOM_DISCOVERY_MINUTE_THRESHOLD;
}

export function openSentenceBlock(openedKeys: readonly string[], key: string): string[] {
  if (openedKeys.includes(key)) {
    return [...openedKeys];
  }
  return [...openedKeys, key];
}

export function areAllSentenceBlocksOpened(
  openedKeys: readonly string[],
  totalBlocks: number,
): boolean {
  return totalBlocks > 0 && openedKeys.length >= totalBlocks;
}
