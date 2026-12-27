import type { ChildProfile } from '../types/api';

export const MAX_CHILD_NAME_LENGTH = 40;

export interface ChildNameValidation {
  valid: boolean;
  trimmed: string;
  error: string | null;
}

export function validateChildName(raw: string): ChildNameValidation {
  const trimmed = raw.trim();
  if (trimmed.length === 0) {
    return {
      valid: false,
      trimmed,
      error: 'お子さまのお名前を入力してください',
    };
  }
  if (Array.from(trimmed).length > MAX_CHILD_NAME_LENGTH) {
    return {
      valid: false,
      trimmed,
      error: `お名前は${MAX_CHILD_NAME_LENGTH}文字以内で入力してください`,
    };
  }
  return { valid: true, trimmed, error: null };
}

export function formatLearningDayRule(timezone: string, rolloverHour: number): string {
  const tz = timezone.trim() || 'Asia/Tokyo';
  const safeHour =
    Number.isInteger(rolloverHour) && rolloverHour >= 0 && rolloverHour <= 23 ? rolloverHour : 4;
  return `${tz}（${safeHour}:00 日付切替）`;
}

export function findActiveChild(
  children: ChildProfile[],
  activeChildId: string,
): ChildProfile | undefined {
  return children.find((child) => child.id === activeChildId) ?? children[0];
}
