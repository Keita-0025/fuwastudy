import type { ChildProfile } from '../types/api';

export const MAX_CHILD_NAME_LENGTH = 40;
export const MAX_CHILDREN_PER_FAMILY = 20;

export interface ChildNameValidation {
  valid: boolean;
  trimmed: string;
  error: string | null;
}

export type InitialAppView = 'home' | 'profile_select' | 'parent';

export interface InitialAppEntryInput {
  authenticated: boolean;
  parentUnlocked: boolean;
  activeChildId: string;
  childrenIds: readonly string[];
  selectedChildIdInTab: string | null;
  parentDirectLink: boolean;
}

export interface InitialAppEntryDecision {
  view: InitialAppView;
  openParentGate: boolean;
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

export function canAddMoreChildren(childrenCount: number): boolean {
  if (!Number.isFinite(childrenCount) || childrenCount < 0) {
    return true;
  }
  return childrenCount < MAX_CHILDREN_PER_FAMILY;
}

export function hasValidTabProfileSelection(
  childrenIds: readonly string[],
  activeChildId: string,
  selectedChildIdInTab: string | null,
): boolean {
  if (!selectedChildIdInTab || selectedChildIdInTab !== activeChildId) {
    return false;
  }
  return childrenIds.includes(selectedChildIdInTab);
}

export function resolveInitialAppEntry(input: InitialAppEntryInput): InitialAppEntryDecision {
  if (!input.authenticated) {
    return { view: 'home', openParentGate: true };
  }
  if (input.parentDirectLink) {
    if (input.parentUnlocked) {
      return { view: 'parent', openParentGate: false };
    }
    return { view: 'home', openParentGate: true };
  }
  if (
    input.childrenIds.length >= 2 &&
    !hasValidTabProfileSelection(input.childrenIds, input.activeChildId, input.selectedChildIdInTab)
  ) {
    return { view: 'profile_select', openParentGate: false };
  }
  return { view: 'home', openParentGate: false };
}
