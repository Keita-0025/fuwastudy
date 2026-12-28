const TAB_SELECTED_CHILD_KEY = 'fuwastudy_tab_selected_child_v1';

export function readTabSelectedChildId(): string | null {
  try {
    const raw = window.sessionStorage.getItem(TAB_SELECTED_CHILD_KEY);
    if (!raw) {
      return null;
    }
    const trimmed = raw.trim();
    return trimmed.length > 0 ? trimmed : null;
  } catch {
    return null;
  }
}

export function writeTabSelectedChildId(childId: string): void {
  try {
    window.sessionStorage.setItem(TAB_SELECTED_CHILD_KEY, childId);
  } catch {
    return;
  }
}

export function clearTabSelectedChildId(): void {
  try {
    window.sessionStorage.removeItem(TAB_SELECTED_CHILD_KEY);
  } catch {
    return;
  }
}
