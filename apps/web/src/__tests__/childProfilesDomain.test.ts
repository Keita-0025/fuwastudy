import { describe, expect, it } from 'vitest';
import { resolveBgmScene } from '../domain/bgmScore';
import {
  MAX_CHILDREN_PER_FAMILY,
  canAddMoreChildren,
  hasValidTabProfileSelection,
  resolveInitialAppEntry,
} from '../domain/childProfiles';

describe('domain/childProfiles entry and profile selector BGM', () => {
  it('enforces 20-child limit and validates tab profile selection boundaries', () => {
    expect(canAddMoreChildren(0)).toBe(true);
    expect(canAddMoreChildren(1)).toBe(true);
    expect(canAddMoreChildren(MAX_CHILDREN_PER_FAMILY - 1)).toBe(true);
    expect(canAddMoreChildren(MAX_CHILDREN_PER_FAMILY)).toBe(false);
    expect(canAddMoreChildren(MAX_CHILDREN_PER_FAMILY + 1)).toBe(false);
    expect(canAddMoreChildren(-1)).toBe(true);
    expect(canAddMoreChildren(Number.NaN)).toBe(true);

    expect(hasValidTabProfileSelection(['c1', 'c2'], 'c2', null)).toBe(false);
    expect(hasValidTabProfileSelection(['c1', 'c2'], 'c2', 'c2')).toBe(true);
    expect(hasValidTabProfileSelection(['c1', 'c2'], 'c1', 'c2')).toBe(false);
    expect(hasValidTabProfileSelection(['c1', 'c2'], 'c1', 'other_family_c1')).toBe(false);
    expect(hasValidTabProfileSelection([], 'c1', 'c1')).toBe(false);
  });

  it('resolves initial entry view by auth, parent direct link, child count, and tab selection priority', () => {
    expect(
      resolveInitialAppEntry({
        authenticated: false,
        parentUnlocked: false,
        activeChildId: 'c1',
        childrenIds: ['c1', 'c2'],
        selectedChildIdInTab: null,
        parentDirectLink: false,
      }),
    ).toEqual({ view: 'home', openParentGate: true });

    expect(
      resolveInitialAppEntry({
        authenticated: true,
        parentUnlocked: false,
        activeChildId: 'c1',
        childrenIds: ['c1', 'c2'],
        selectedChildIdInTab: null,
        parentDirectLink: true,
      }),
    ).toEqual({ view: 'home', openParentGate: true });

    expect(
      resolveInitialAppEntry({
        authenticated: true,
        parentUnlocked: true,
        activeChildId: 'c1',
        childrenIds: ['c1', 'c2'],
        selectedChildIdInTab: null,
        parentDirectLink: true,
      }),
    ).toEqual({ view: 'parent', openParentGate: false });

    expect(
      resolveInitialAppEntry({
        authenticated: true,
        parentUnlocked: false,
        activeChildId: 'c1',
        childrenIds: ['c1'],
        selectedChildIdInTab: null,
        parentDirectLink: false,
      }),
    ).toEqual({ view: 'home', openParentGate: false });

    expect(
      resolveInitialAppEntry({
        authenticated: true,
        parentUnlocked: false,
        activeChildId: 'c1',
        childrenIds: ['c1', 'c2'],
        selectedChildIdInTab: null,
        parentDirectLink: false,
      }),
    ).toEqual({ view: 'profile_select', openParentGate: false });

    expect(
      resolveInitialAppEntry({
        authenticated: true,
        parentUnlocked: false,
        activeChildId: 'c2',
        childrenIds: ['c1', 'c2'],
        selectedChildIdInTab: 'c2',
        parentDirectLink: false,
      }),
    ).toEqual({ view: 'home', openParentGate: false });

    expect(
      resolveInitialAppEntry({
        authenticated: true,
        parentUnlocked: false,
        activeChildId: 'c1',
        childrenIds: ['c1', 'c2'],
        selectedChildIdInTab: 'c2',
        parentDirectLink: false,
      }),
    ).toEqual({ view: 'profile_select', openParentGate: false });

    expect(
      resolveInitialAppEntry({
        authenticated: true,
        parentUnlocked: false,
        activeChildId: 'c1',
        childrenIds: ['c1', 'c2'],
        selectedChildIdInTab: 'foreign_child',
        parentDirectLink: false,
      }),
    ).toEqual({ view: 'profile_select', openParentGate: false });
  });

  it('routes profile_select view to the home BGM scene', () => {
    expect(resolveBgmScene('profile_select')).toBe('home');
  });
});
