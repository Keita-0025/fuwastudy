export interface Point2D {
  x: number;
  y: number;
}

export interface BoundingRect {
  left: number;
  top: number;
  width: number;
  height: number;
}

export const MIN_STROKE_POINTS = 2;
export const STICKER_MIN_NORM = 0.08;
export const STICKER_MAX_NORM = 0.92;

export function computeHourHandAngleDeg(hour: number, minute: number): number {
  return ((hour % 12) + minute / 60) * 30 - 90;
}

export function computeMinuteHandAngleDeg(minute: number): number {
  return minute * 6 - 90;
}

export function computeClockRoomArcAngles(roomHour: number): { startDeg: number; endDeg: number } {
  const startDeg = (roomHour % 12) * 30 - 90;
  return {
    startDeg,
    endDeg: startDeg + 30,
  };
}

export function polarToCartesian(
  cx: number,
  cy: number,
  angleDeg: number,
  radius: number,
): Point2D {
  const rad = (angleDeg * Math.PI) / 180;
  return {
    x: cx + radius * Math.cos(rad),
    y: cy + radius * Math.sin(rad),
  };
}

export function clampNormalizedCoord(value: number): number {
  return Math.min(1, Math.max(0, value));
}

export function normalizeCanvasPoint(
  clientX: number,
  clientY: number,
  rect: BoundingRect,
): Point2D {
  if (rect.width <= 0 || rect.height <= 0) {
    return { x: 0, y: 0 };
  }
  return {
    x: clampNormalizedCoord((clientX - rect.left) / rect.width),
    y: clampNormalizedCoord((clientY - rect.top) / rect.height),
  };
}

export function isValidStroke(points: readonly Point2D[]): boolean {
  return points.length >= MIN_STROKE_POINTS;
}

export function clampStickerCoord(value: number): number {
  return Math.min(STICKER_MAX_NORM, Math.max(STICKER_MIN_NORM, value));
}

export function normalizeStickerPoint(
  clientX: number,
  clientY: number,
  rect: BoundingRect,
): Point2D {
  if (rect.width <= 0 || rect.height <= 0) {
    return { x: STICKER_MIN_NORM, y: STICKER_MIN_NORM };
  }
  return {
    x: clampStickerCoord((clientX - rect.left) / rect.width),
    y: clampStickerCoord((clientY - rect.top) / rect.height),
  };
}

export function computeDefaultLocalStickerPosition(index: number): Point2D {
  const safeIndex = Math.max(0, Math.floor(index));
  return {
    x: Math.min(0.85, 0.2 + (safeIndex % 4) * 0.2),
    y: Math.min(0.85, Math.max(STICKER_MIN_NORM, 0.72 - Math.floor(safeIndex / 4) * 0.22)),
  };
}
