import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from '../App';
import { ParentChildSwitcher } from '../components/ParentChildSwitcher';
import { ParentDashboard } from '../components/ParentDashboard';
import { apiClient } from '../lib/apiClient';
import type {
  AuthSession,
  ChildProfile,
  CurriculumTree,
  LineReportPreviewResponse,
  ParentAnalyticsResponse,
  PlaySession,
  RewardState,
} from '../types/api';

const PRIMARY_CHILD: ChildProfile = {
  id: 'child_primary',
  family_id: 'fam_primary',
  name: 'ひまり',
  theme_id: 'sky',
  started_at: '2026-12-01T00:00:00Z',
  created_at: '2026-12-01T00:00:00Z',
};

const SECOND_CHILD: ChildProfile = {
  id: 'child_second',
  family_id: 'fam_primary',
  name: 'そうた',
  theme_id: 'lavender',
  started_at: '2026-12-05T00:00:00Z',
  created_at: '2026-12-05T00:00:00Z',
};

function makeEmptyAnalytics(): ParentAnalyticsResponse {
  return {
    layer_heatmap: [],
    skill_stats: [],
    latency_gaps: [],
    confusion_pairs: [],
    pdca_history: [],
    handwriting_gallery: [],
    two_month_goals: [],
  };
}

function makeLinePreview(childName: string): LineReportPreviewResponse {
  return {
    frequency: 'daily',
    preview: {
      id: 'rep_rename_1',
      child_id: PRIMARY_CHILD.id,
      date: '2026-12-28',
      trigger_source: 'manual',
      delivery_mode: 'preview_stub',
      status: 'preview',
      highlights: 'きょうも がんばったよ！',
      best_handwriting_url: '',
      best_handwriting_char: '',
      trying_now: 'つぎの ステージに ちょうせんちゅう！',
      parent_url: 'https://fuwastudy.example.com/?parent=1',
      message_text: `【ふわスタ きょうの ${childName} レポート】`,
      created_at: '2026-12-28T10:00:00Z',
    },
    history: [],
  };
}

function makeReward(themeId: 'sky' | 'pink' | 'lavender' = 'sky'): RewardState {
  return {
    stones: 60,
    shards: 0,
    gacha_tickets: 1,
    pity_counter: 0,
    login_streak: 2,
    total_login_days: 5,
    max_login_streak: 2,
    claimed_today: true,
    claimed_login_milestones: [],
    claimed_learning_milestones: [],
    learning_milestones: [],
    daily_practice_stones_earned: 0,
    daily_practice_stones_limit: 15,
    theme_id: themeId,
    equipped_accessories: [],
    room_furniture: [],
    owned_item_ids: [],
    catalog: [],
    sticker_placements: [],
    letters: [],
    real_tickets: [],
  };
}

function makeTree(): CurriculumTree {
  return {
    subjects: [
      {
        id: 'math',
        name: 'さんすう',
        icon: '🍓',
        layer_default: 1,
        wave: 1,
        enabled: true,
        color: '#fb923c',
      },
    ],
    units: [
      {
        id: 'math-u1',
        subject_id: 'math',
        title: '10までのかず',
        order: 1,
        skill_ids: ['math_num_zero'],
        crown_test_ready: false,
        unlocked: true,
        boss_cleared: false,
        cleared_count: 1,
        mastered_count: 0,
        total_count: 5,
        stage_status: 'active',
      },
    ],
    skills: [],
    intro_gear_active: false,
  };
}

function makePrefetchSession(): PlaySession {
  return {
    session_id: 'ps_rename_prefetch',
    subject_id: 'math',
    unit_id: 'math-u1',
    mode: 'practice',
    intro_gear_active: false,
    no_hint: false,
    questions: [],
  };
}

describe('Child profile rename UI', () => {
  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    window.history.replaceState({}, '', '/');
  });

  afterEach(() => {
    cleanup();
    localStorage.clear();
    sessionStorage.clear();
    window.history.replaceState({}, '', '/');
    vi.restoreAllMocks();
  });

  it('renames primary child via ParentChildSwitcher, trims spaces, validates empty/41+ chars, supports cancel/Escape, prevents double submit, and shows API errors', async () => {
    const deferred: { resolve: (() => void) | null } = { resolve: null };
    const onRenameChild = vi.fn().mockImplementation(
      () =>
        new Promise<void>((resolve) => {
          deferred.resolve = resolve;
        }),
    );

    const { rerender } = render(
      <ParentChildSwitcher
        childrenList={[PRIMARY_CHILD, SECOND_CHILD]}
        activeChildId={PRIMARY_CHILD.id}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        onSwitchChild={vi.fn().mockResolvedValue(undefined)}
        onCreateChild={vi.fn().mockResolvedValue(undefined)}
        onRenameChild={onRenameChild}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    const input = screen.getByLabelText('ひまりの新しい名前') as HTMLInputElement;
    expect(input.value).toBe('ひまり');

    fireEvent.change(input, { target: { value: '   ' } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    expect(screen.getByRole('alert').textContent).toContain('お子さまのお名前を入力してください');
    expect(onRenameChild).not.toHaveBeenCalled();

    fireEvent.change(input, { target: { value: 'あ'.repeat(41) } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    expect(screen.getByRole('alert').textContent).toContain('40文字以内');
    expect(onRenameChild).not.toHaveBeenCalled();

    fireEvent.keyDown(input, { key: 'Escape' });
    expect(screen.queryByLabelText('ひまりの新しい名前')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    fireEvent.click(screen.getByRole('button', { name: 'キャンセル' }));
    expect(screen.queryByLabelText('ひまりの新しい名前')).toBeNull();

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    const editInput = screen.getByLabelText('ひまりの新しい名前');
    fireEvent.change(editInput, { target: { value: '  あかり  ' } });
    const saveBtn = screen.getByRole('button', { name: '保存' });
    fireEvent.click(saveBtn);
    fireEvent.click(saveBtn);
    expect(onRenameChild).toHaveBeenCalledTimes(1);
    expect(onRenameChild).toHaveBeenCalledWith(PRIMARY_CHILD.id, 'あかり');

    deferred.resolve?.();
    await waitFor(() => {
      expect(screen.queryByLabelText('ひまりの新しい名前')).toBeNull();
    });

    rerender(
      <ParentChildSwitcher
        childrenList={[{ ...PRIMARY_CHILD, name: 'あかり' }, SECOND_CHILD]}
        activeChildId={PRIMARY_CHILD.id}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        onSwitchChild={vi.fn().mockResolvedValue(undefined)}
        onCreateChild={vi.fn().mockResolvedValue(undefined)}
        onRenameChild={vi.fn().mockRejectedValue(new Error('サーバー保存エラー'))}
      />,
    );

    expect(screen.getByText('あかり')).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: 'そうたの名前を変更' }));
    const secondInput = screen.getByLabelText('そうたの新しい名前');
    fireEvent.change(secondInput, { target: { value: 'りく' } });
    fireEvent.submit(secondInput.closest('form') as HTMLFormElement);

    await waitFor(() => {
      expect(screen.getByRole('alert').textContent).toBe('サーバー保存エラー');
    });
    expect(screen.getByLabelText('そうたの新しい名前')).toBeTruthy();
  });

  it('updates ParentDashboard status and refreshes active child LINE preview after rename', async () => {
    let currentName = 'ひまり';
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(makeEmptyAnalytics());
    vi.spyOn(apiClient, 'getLineReportPreview').mockImplementation(async () =>
      makeLinePreview(currentName),
    );
    const onRenameChild = vi.fn().mockImplementation(async (_id: string, nextName: string) => {
      currentName = nextName;
    });

    const { rerender } = render(
      <ParentDashboard
        childName={currentName}
        activeChildId={PRIMARY_CHILD.id}
        childrenList={[PRIMARY_CHILD]}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        reward={makeReward('sky')}
        initialTickets={[]}
        localAssets={[]}
        onLocalAssetsChange={vi.fn()}
        onSwitchChild={vi.fn().mockResolvedValue(undefined)}
        onCreateChild={vi.fn().mockResolvedValue(undefined)}
        onRenameChild={onRenameChild}
        onTicketsSaved={vi.fn()}
        onExit={vi.fn()}
      />,
    );

    await screen.findByText(/3層顕微鏡ダッシュボード（ひまり）/);
    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    fireEvent.change(screen.getByLabelText('ひまりの新しい名前'), { target: { value: 'みお' } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));

    await waitFor(() => {
      expect(onRenameChild).toHaveBeenCalledWith(PRIMARY_CHILD.id, 'みお');
    });
    await screen.findByText('お名前を「みお」に変更しました。');

    rerender(
      <ParentDashboard
        childName="みお"
        activeChildId={PRIMARY_CHILD.id}
        childrenList={[{ ...PRIMARY_CHILD, name: 'みお' }]}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        reward={makeReward('sky')}
        initialTickets={[]}
        localAssets={[]}
        onLocalAssetsChange={vi.fn()}
        onSwitchChild={vi.fn().mockResolvedValue(undefined)}
        onCreateChild={vi.fn().mockResolvedValue(undefined)}
        onRenameChild={onRenameChild}
        onTicketsSaved={vi.fn()}
        onExit={vi.fn()}
      />,
    );

    expect(screen.getByText(/3層顕微鏡ダッシュボード（みお）/)).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: /家族LINEレポート/ }));
    await screen.findByText('【ふわスタ きょうの みお レポート】');
  });

  it('propagates renamed primary child across ParentDashboard, ProfileSelector, and HomeRoom in App', async () => {
    let childrenState: ChildProfile[] = [PRIMARY_CHILD, SECOND_CHILD];
    let activeChildId = PRIMARY_CHILD.id;
    let parentUnlocked = true;

    const currentSession = (): AuthSession => {
      const active = childrenState.find((c) => c.id === activeChildId) ?? PRIMARY_CHILD;
      return {
        authenticated: true,
        parent_unlocked: parentUnlocked,
        child_id: active.id,
        child_name: active.name,
        active_child_id: active.id,
        timezone: 'Asia/Tokyo',
        day_rollover_hour: 4,
        children: childrenState,
        family_email: 'family@example.com',
        dev_mode: true,
      };
    };

    window.history.replaceState({}, '', '/?parent=1');
    vi.spyOn(apiClient, 'getSession').mockImplementation(async () => currentSession());
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    vi.spyOn(apiClient, 'startSession').mockResolvedValue(makePrefetchSession());
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(makeEmptyAnalytics());
    vi.spyOn(apiClient, 'getLineReportPreview').mockImplementation(async () =>
      makeLinePreview(childrenState[0]?.name ?? PRIMARY_CHILD.name),
    );
    const updateSpy = vi
      .spyOn(apiClient, 'updateChildName')
      .mockImplementation(async (childId, nextName) => {
        childrenState = childrenState.map((c) => (c.id === childId ? { ...c, name: nextName } : c));
        return childrenState.find((c) => c.id === childId) ?? PRIMARY_CHILD;
      });
    vi.spyOn(apiClient, 'lockParentPin').mockImplementation(async () => {
      parentUnlocked = false;
    });
    vi.spyOn(apiClient, 'switchActiveChild').mockImplementation(async (childId) => {
      activeChildId = childId;
      return currentSession();
    });

    render(<App />);

    await screen.findByText(/3層顕微鏡ダッシュボード（ひまり）/);

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    fireEvent.change(screen.getByLabelText('ひまりの新しい名前'), { target: { value: 'あかり' } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));

    await waitFor(() => {
      expect(updateSpy).toHaveBeenCalledWith(PRIMARY_CHILD.id, 'あかり');
    });
    await screen.findByText(/3層顕微鏡ダッシュボード（あかり）/);

    fireEvent.click(screen.getByRole('button', { name: /ロックして『だれがつかう？』へ/ }));
    await screen.findByRole('heading', { name: 'だれが つかう？' });
    const renamedProfileBtn = screen.getByRole('button', { name: /あかり.*そらいろ/ });
    expect(renamedProfileBtn).toBeTruthy();

    fireEvent.click(renamedProfileBtn);
    await screen.findByText(/あかりの ふわスタおへや/);
  });

  it('preserves input selection across childrenList rerenders, ignores IME Escape, and restores focus on cancel', () => {
    const { rerender } = render(
      <ParentChildSwitcher
        childrenList={[PRIMARY_CHILD, SECOND_CHILD]}
        activeChildId={PRIMARY_CHILD.id}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        onSwitchChild={vi.fn().mockResolvedValue(undefined)}
        onCreateChild={vi.fn().mockResolvedValue(undefined)}
        onRenameChild={vi.fn().mockResolvedValue(undefined)}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    const input = screen.getByLabelText('ひまりの新しい名前') as HTMLInputElement;
    const selectSpy = vi.spyOn(input, 'select');

    rerender(
      <ParentChildSwitcher
        childrenList={[{ ...PRIMARY_CHILD }, { ...SECOND_CHILD }]}
        activeChildId={PRIMARY_CHILD.id}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        onSwitchChild={vi.fn().mockResolvedValue(undefined)}
        onCreateChild={vi.fn().mockResolvedValue(undefined)}
        onRenameChild={vi.fn().mockResolvedValue(undefined)}
      />,
    );
    expect(selectSpy).not.toHaveBeenCalled();

    fireEvent.keyDown(input, { key: 'Escape', isComposing: true });
    expect(screen.getByLabelText('ひまりの新しい名前')).toBeTruthy();

    fireEvent.keyDown(input, { key: 'Escape' });
    expect(screen.queryByLabelText('ひまりの新しい名前')).toBeNull();
    expect(document.activeElement).toBe(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
  });

  it('ignores stale LINE preview response from an earlier rename during rapid back-to-back renames', async () => {
    const resolvers: Array<(v: LineReportPreviewResponse) => void> = [];
    let callIdx = 0;
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(makeEmptyAnalytics());
    vi.spyOn(apiClient, 'getLineReportPreview').mockImplementation(() => {
      callIdx += 1;
      if (callIdx === 1) {
        return Promise.resolve(makeLinePreview('ひまり'));
      }
      return new Promise<LineReportPreviewResponse>((resolve) => {
        resolvers.push(resolve);
      });
    });

    const onRenameChild = vi.fn().mockResolvedValue(undefined);
    render(
      <ParentDashboard
        childName="ひまり"
        activeChildId={PRIMARY_CHILD.id}
        childrenList={[PRIMARY_CHILD]}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        reward={makeReward('sky')}
        initialTickets={[]}
        localAssets={[]}
        onLocalAssetsChange={vi.fn()}
        onSwitchChild={vi.fn().mockResolvedValue(undefined)}
        onCreateChild={vi.fn().mockResolvedValue(undefined)}
        onRenameChild={onRenameChild}
        onTicketsSaved={vi.fn()}
        onExit={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: /家族LINEレポート/ }));
    await screen.findByText('【ふわスタ きょうの ひまり レポート】');

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    fireEvent.change(screen.getByLabelText('ひまりの新しい名前'), { target: { value: 'あかり' } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    await waitFor(() => {
      expect(resolvers.length).toBe(1);
    });

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    fireEvent.change(screen.getByLabelText('ひまりの新しい名前'), { target: { value: 'みお' } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    await waitFor(() => {
      expect(resolvers.length).toBe(2);
    });

    resolvers[1]?.(makeLinePreview('みお'));
    await screen.findByText('【ふわスタ きょうの みお レポート】');

    resolvers[0]?.(makeLinePreview('あかり'));
    await waitFor(() => {
      expect(screen.getByText('【ふわスタ きょうの みお レポート】')).toBeTruthy();
    });
    expect(screen.queryByText('【ふわスタ きょうの あかり レポート】')).toBeNull();
  });

  it('keeps committed rename succeeded even when follow-up session resync fails in App', async () => {
    let getSessionCalls = 0;
    window.history.replaceState({}, '', '/?parent=1');
    vi.spyOn(apiClient, 'getSession').mockImplementation(async () => {
      getSessionCalls += 1;
      if (getSessionCalls === 1) {
        return {
          authenticated: true,
          parent_unlocked: true,
          child_id: PRIMARY_CHILD.id,
          child_name: PRIMARY_CHILD.name,
          active_child_id: PRIMARY_CHILD.id,
          timezone: 'Asia/Tokyo',
          day_rollover_hour: 4,
          children: [PRIMARY_CHILD],
          family_email: 'family@example.com',
          dev_mode: true,
        };
      }
      throw new Error('一時的なセッション再同期エラー');
    });
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    vi.spyOn(apiClient, 'startSession').mockResolvedValue(makePrefetchSession());
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(makeEmptyAnalytics());
    vi.spyOn(apiClient, 'getLineReportPreview').mockResolvedValue(makeLinePreview('ひまり'));
    vi.spyOn(apiClient, 'updateChildName').mockResolvedValue({
      ...PRIMARY_CHILD,
      name: 'ゆい',
    });

    render(<App />);
    await screen.findByText(/3層顕微鏡ダッシュボード（ひまり）/);

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    fireEvent.change(screen.getByLabelText('ひまりの新しい名前'), { target: { value: 'ゆい' } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));

    await screen.findByText(/3層顕微鏡ダッシュボード（ゆい）/);
    expect(screen.queryByLabelText('ひまりの新しい名前')).toBeNull();
    expect(screen.queryByText('一時的なセッション再同期エラー')).toBeNull();
  });

  it('prevents an earlier in-flight refreshCoreData from reverting a committed rename', async () => {
    let getSessionCalls = 0;
    const staleTreeDeferred: { resolve: ((t: CurriculumTree) => void) | null } = { resolve: null };
    let treeCalls = 0;

    window.history.replaceState({}, '', '/?parent=1');
    vi.spyOn(apiClient, 'getSession').mockImplementation(async () => {
      getSessionCalls += 1;
      const renamed = getSessionCalls >= 3;
      const child = renamed ? { ...PRIMARY_CHILD, name: 'あかり' } : PRIMARY_CHILD;
      return {
        authenticated: true,
        parent_unlocked: true,
        child_id: child.id,
        child_name: child.name,
        active_child_id: child.id,
        timezone: 'Asia/Tokyo',
        day_rollover_hour: 4,
        children: [child],
        family_email: 'family@example.com',
        dev_mode: true,
      };
    });
    vi.spyOn(apiClient, 'getCurriculumTree').mockImplementation(() => {
      treeCalls += 1;
      if (treeCalls === 2) {
        return new Promise<CurriculumTree>((resolve) => {
          staleTreeDeferred.resolve = resolve;
        });
      }
      return Promise.resolve(makeTree());
    });
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    vi.spyOn(apiClient, 'startSession').mockResolvedValue(makePrefetchSession());
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(makeEmptyAnalytics());
    vi.spyOn(apiClient, 'getLineReportPreview').mockResolvedValue(makeLinePreview('ひまり'));
    vi.spyOn(apiClient, 'saveRealTickets').mockResolvedValue([
      { id: 'rt_1', title: 'アイス', required_crowns: 5, current_crowns: 0, redeemed: false },
    ]);
    vi.spyOn(apiClient, 'updateChildName').mockResolvedValue({
      ...PRIMARY_CHILD,
      name: 'あかり',
    });

    render(<App />);
    await screen.findByText(/3層顕微鏡ダッシュボード（ひまり）/);

    fireEvent.click(screen.getByRole('button', { name: /ご褒美・こえ・端末内キャラ/ }));
    const ticketInput = await screen.findByPlaceholderText('例：週末にパフェを食べに行く');
    fireEvent.change(ticketInput, { target: { value: 'アイス' } });
    fireEvent.click(screen.getByRole('button', { name: '追加' }));
    await waitFor(() => {
      expect(staleTreeDeferred.resolve).not.toBeNull();
    });

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    fireEvent.change(screen.getByLabelText('ひまりの新しい名前'), { target: { value: 'あかり' } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    await screen.findByText(/3層顕微鏡ダッシュボード（あかり）/);

    staleTreeDeferred.resolve?.(makeTree());
    await waitFor(() => {
      expect(screen.getByText(/3層顕微鏡ダッシュボード（あかり）/)).toBeTruthy();
    });
    expect(screen.queryByText(/3層顕微鏡ダッシュボード（ひまり）/)).toBeNull();
  });

  it('transitions to ProfileSelector without blank screen when parent PIN expires during post-rename resync', async () => {
    let getSessionCalls = 0;
    window.history.replaceState({}, '', '/?parent=1');
    vi.spyOn(apiClient, 'getSession').mockImplementation(async () => {
      getSessionCalls += 1;
      if (getSessionCalls === 1) {
        return {
          authenticated: true,
          parent_unlocked: true,
          child_id: PRIMARY_CHILD.id,
          child_name: PRIMARY_CHILD.name,
          active_child_id: PRIMARY_CHILD.id,
          timezone: 'Asia/Tokyo',
          day_rollover_hour: 4,
          children: [PRIMARY_CHILD],
          family_email: 'family@example.com',
          dev_mode: true,
        };
      }
      const renamed = { ...PRIMARY_CHILD, name: 'あかり' };
      return {
        authenticated: true,
        parent_unlocked: false,
        child_id: renamed.id,
        child_name: renamed.name,
        active_child_id: renamed.id,
        timezone: 'Asia/Tokyo',
        day_rollover_hour: 4,
        children: [renamed],
        family_email: 'family@example.com',
        dev_mode: true,
      };
    });
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    vi.spyOn(apiClient, 'startSession').mockResolvedValue(makePrefetchSession());
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(makeEmptyAnalytics());
    vi.spyOn(apiClient, 'getLineReportPreview').mockResolvedValue(makeLinePreview('ひまり'));
    vi.spyOn(apiClient, 'updateChildName').mockResolvedValue({
      ...PRIMARY_CHILD,
      name: 'あかり',
    });

    render(<App />);
    await screen.findByText(/3層顕微鏡ダッシュボード（ひまり）/);

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    fireEvent.change(screen.getByLabelText('ひまりの新しい名前'), { target: { value: 'あかり' } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    expect(screen.getByRole('button', { name: /あかり.*そらいろ/ })).toBeTruthy();
  });

  it('keeps in-flight rename LINE preview when a concurrent test send fails', async () => {
    const renamePreviewDeferred: { resolve: ((v: LineReportPreviewResponse) => void) | null } = {
      resolve: null,
    };
    let previewCalls = 0;
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(makeEmptyAnalytics());
    vi.spyOn(apiClient, 'getLineReportPreview').mockImplementation(() => {
      previewCalls += 1;
      if (previewCalls === 1) {
        return Promise.resolve(makeLinePreview('ひまり'));
      }
      return new Promise<LineReportPreviewResponse>((resolve) => {
        renamePreviewDeferred.resolve = resolve;
      });
    });
    vi.spyOn(apiClient, 'sendTestLineReport').mockRejectedValue(new Error('LINE送信エラー'));

    render(
      <ParentDashboard
        childName="ひまり"
        activeChildId={PRIMARY_CHILD.id}
        childrenList={[PRIMARY_CHILD]}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        reward={makeReward('sky')}
        initialTickets={[]}
        localAssets={[]}
        onLocalAssetsChange={vi.fn()}
        onSwitchChild={vi.fn().mockResolvedValue(undefined)}
        onCreateChild={vi.fn().mockResolvedValue(undefined)}
        onRenameChild={vi.fn().mockResolvedValue(undefined)}
        onTicketsSaved={vi.fn()}
        onExit={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: /家族LINEレポート/ }));
    await screen.findByText('【ふわスタ きょうの ひまり レポート】');

    fireEvent.click(screen.getByRole('button', { name: 'ひまりの名前を変更' }));
    fireEvent.change(screen.getByLabelText('ひまりの新しい名前'), { target: { value: 'あかり' } });
    fireEvent.click(screen.getByRole('button', { name: '保存' }));
    await waitFor(() => {
      expect(renamePreviewDeferred.resolve).not.toBeNull();
    });

    fireEvent.click(screen.getByRole('button', { name: /📤 手動テスト送信/ }));
    await screen.findByText('LINE送信エラー');

    renamePreviewDeferred.resolve?.(makeLinePreview('あかり'));
    await screen.findByText('【ふわスタ きょうの あかり レポート】');
  });
});
