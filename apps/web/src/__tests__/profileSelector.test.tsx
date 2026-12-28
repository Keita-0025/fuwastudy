import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from '../App';
import { ProfileSelector } from '../components/ProfileSelector';
import { apiClient } from '../lib/apiClient';
import * as audioLib from '../lib/audio';
import * as bgmLib from '../lib/bgm';
import { enqueueAttempt } from '../lib/offlineQueue';
import type {
  AuthSession,
  ChildProfile,
  CurriculumTree,
  LineReportPreviewResponse,
  ParentAnalyticsResponse,
  PlaySession,
  RewardState,
} from '../types/api';

const CHILD_1: ChildProfile = {
  id: 'child_1',
  family_id: 'fam_1',
  name: 'ひまり',
  theme_id: 'sky',
  started_at: '2026-12-01T00:00:00Z',
  created_at: '2026-12-01T00:00:00Z',
};

const CHILD_2: ChildProfile = {
  id: 'child_2',
  family_id: 'fam_1',
  name: 'そうた',
  theme_id: 'lavender',
  started_at: '2026-12-05T00:00:00Z',
  created_at: '2026-12-05T00:00:00Z',
};

function makeSession(overrides: Partial<AuthSession> = {}): AuthSession {
  const children = overrides.children ?? [CHILD_1];
  const active = children[0] ?? CHILD_1;
  return {
    authenticated: true,
    parent_unlocked: false,
    child_id: active.id,
    child_name: active.name,
    active_child_id: active.id,
    timezone: 'Asia/Tokyo',
    day_rollover_hour: 4,
    children,
    family_email: 'family@example.com',
    dev_mode: true,
    ...overrides,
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

function makeEmptyLine(): LineReportPreviewResponse {
  return {
    frequency: 'daily',
    preview: {
      id: 'rep_1',
      child_id: 'child_1',
      date: '2026-12-28',
      trigger_source: 'manual',
      delivery_mode: 'preview_stub',
      status: 'preview',
      highlights: 'きょうも がんばったよ！',
      best_handwriting_url: '',
      best_handwriting_char: '',
      trying_now: 'つぎの ステージに ちょうせんちゅう！',
      parent_url: 'https://fuwastudy.example.com/?parent=1',
      message_text: 'レポート本文',
      created_at: '2026-12-28T10:00:00Z',
    },
    history: [],
  };
}

function makePrefetchSession(): PlaySession {
  return {
    session_id: 'ps_prefetch',
    subject_id: 'math',
    unit_id: 'math-u1',
    mode: 'practice',
    intro_gear_active: false,
    no_hint: false,
    questions: [],
  };
}

describe('ProfileSelector UX and parent PIN routing', () => {
  const originalOnline = Object.getOwnPropertyDescriptor(navigator, 'onLine');

  beforeEach(() => {
    localStorage.clear();
    sessionStorage.clear();
    window.history.replaceState({}, '', '/');
    vi.spyOn(apiClient, 'startSession').mockResolvedValue(makePrefetchSession());
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(makeEmptyAnalytics());
    vi.spyOn(apiClient, 'getLineReportPreview').mockResolvedValue(makeEmptyLine());
  });

  afterEach(() => {
    cleanup();
    localStorage.clear();
    sessionStorage.clear();
    window.history.replaceState({}, '', '/');
    if (originalOnline) {
      Object.defineProperty(navigator, 'onLine', originalOnline);
    }
    vi.restoreAllMocks();
  });

  it('goes straight to HomeRoom for a single child and opens ProfileSelector on single tap of compact switcher', async () => {
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(makeSession({ children: [CHILD_1] }));
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));

    render(<App />);

    await screen.findByText(/ひまりの ふわスタおへや/);
    expect(screen.queryByText(/3びょう ながおし/)).toBeNull();

    const switcherBtn = screen.getByRole('button', { name: /ひまりのプロフィールをきりかえる/ });
    fireEvent.click(switcherBtn);

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    expect(screen.getByRole('button', { name: /パパ・ママ（かんりがめん）/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /おこさまを ついか/ })).toBeTruthy();
  });

  it('shows ProfileSelector for 2+ children, switches child without PIN, and preserves selection across reload in same tab', async () => {
    let activeChild = CHILD_1;
    vi.spyOn(apiClient, 'getSession').mockImplementation(async () =>
      makeSession({
        children: [CHILD_1, CHILD_2],
        active_child_id: activeChild.id,
        child_id: activeChild.id,
        child_name: activeChild.name,
      }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockImplementation(async () =>
      makeReward(activeChild.theme_id),
    );
    const switchSpy = vi.spyOn(apiClient, 'switchActiveChild').mockImplementation(async (id) => {
      activeChild = id === CHILD_2.id ? CHILD_2 : CHILD_1;
      return makeSession({
        children: [CHILD_1, CHILD_2],
        active_child_id: activeChild.id,
        child_id: activeChild.id,
        child_name: activeChild.name,
      });
    });

    const { unmount } = render(<App />);

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    fireEvent.click(screen.getByRole('button', { name: /そうた.*こあくま/ }));

    await screen.findByText(/そうたの ふわスタおへや/);
    expect(switchSpy).toHaveBeenCalledWith(CHILD_2.id);

    unmount();
    render(<App />);

    await screen.findByText(/そうたの ふわスタおへや/);
    expect(screen.queryByRole('heading', { name: 'だれが つかう？' })).toBeNull();
  });

  it('blocks switching to another child when offline with unsent attempts to prevent log mixing', async () => {
    await enqueueAttempt({
      client_event_id: 'ev_unsent_1',
      session_id: 's1',
      question_id: 'q1',
      skill_id: 'math_add_1_2',
      subject_id: 'math',
      mode: 'practice',
      selected_id: 'opt_3',
      expected_id: 'opt_3',
      is_correct: true,
      response_ms: 1500,
      used_hint: false,
      discovery_completed: false,
      answered_at: '2026-12-28T00:00:00Z',
    });
    Object.defineProperty(navigator, 'onLine', { configurable: true, value: false });

    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2] }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    const switchSpy = vi.spyOn(apiClient, 'switchActiveChild');

    render(<App />);

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    fireEvent.click(screen.getByRole('button', { name: /そうた.*こあくま/ }));

    await screen.findByRole('alert');
    expect(screen.getByRole('alert').textContent).toContain('未送信の学習記録があります');
    expect(switchSpy).not.toHaveBeenCalled();
  });

  it('requires parent PIN for parent dashboard & add-child actions, focuses add form, and re-locks on exit', async () => {
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2], parent_unlocked: true }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    const lockSpy = vi.spyOn(apiClient, 'lockParentPin').mockResolvedValue(undefined);
    const verifySpy = vi
      .spyOn(apiClient, 'verifyParentPin')
      .mockResolvedValue(makeSession({ children: [CHILD_1, CHILD_2], parent_unlocked: true }));

    render(<App />);

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    await waitFor(() => {
      expect(lockSpy).toHaveBeenCalledTimes(1);
    });

    fireEvent.click(screen.getByRole('button', { name: /おこさまを ついか/ }));
    const pinInput = await screen.findByPlaceholderText('親PINを入力');
    fireEvent.change(pinInput, { target: { value: '1234' } });
    fireEvent.click(screen.getByRole('button', { name: '親ダッシュボードを開く' }));

    await screen.findByText(/パパ・ママ専用 3層顕微鏡ダッシュボード/);
    expect(verifySpy).toHaveBeenCalledWith('1234');

    const addInput = screen.getByPlaceholderText(/追加するお子さまの名前/);
    await waitFor(() => {
      expect(document.activeElement).toBe(addInput);
    });

    fireEvent.click(screen.getByRole('button', { name: /ロックして『だれがつかう？』へ/ }));

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    expect(lockSpy).toHaveBeenCalledTimes(2);
  });

  it('keeps ?parent=1 direct link going straight to PIN modal and ParentDashboard even with 2+ children', async () => {
    window.history.replaceState({}, '', '/?parent=1');
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2], parent_unlocked: false }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    vi.spyOn(apiClient, 'verifyParentPin').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2], parent_unlocked: true }),
    );

    render(<App />);

    const pinInput = await screen.findByPlaceholderText('親PINを入力');
    expect(screen.queryByRole('heading', { name: 'だれが つかう？' })).toBeNull();
    fireEvent.change(pinInput, { target: { value: '1234' } });
    fireEvent.click(screen.getByRole('button', { name: '親ダッシュボードを開く' }));

    await screen.findByText(/パパ・ママ専用 3層顕微鏡ダッシュボード/);
  });

  it('hides the add-child button when 20 children are already registered', () => {
    const twentyChildren: ChildProfile[] = Array.from({ length: 20 }, (_, idx) => ({
      id: `child_${idx + 1}`,
      family_id: 'fam_1',
      name: `こどもの${idx + 1}`,
      theme_id: 'sky',
      started_at: '2026-12-01T00:00:00Z',
      created_at: '2026-12-01T00:00:00Z',
    }));

    render(
      <ProfileSelector
        childrenList={twentyChildren}
        onSelectChild={vi.fn().mockResolvedValue(undefined)}
        onOpenParentDashboard={vi.fn()}
        onRequestAddChild={vi.fn()}
      />,
    );

    expect(screen.getByRole('button', { name: /パパ・ママ（かんりがめん）/ })).toBeTruthy();
    expect(screen.queryByRole('button', { name: /おこさまを ついか/ })).toBeNull();
  });

  it('re-locks parent PIN on single-child home boot and opens ParentDashboard without auto-focusing add input via parent card', async () => {
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1], parent_unlocked: true }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    const lockSpy = vi.spyOn(apiClient, 'lockParentPin').mockResolvedValue(undefined);
    vi.spyOn(apiClient, 'verifyParentPin').mockResolvedValue(
      makeSession({ children: [CHILD_1], parent_unlocked: true }),
    );

    render(<App />);

    await screen.findByText(/ひまりの ふわスタおへや/);
    expect(lockSpy).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: /ひまりのプロフィールをきりかえる/ }));
    await screen.findByRole('heading', { name: 'だれが つかう？' });

    fireEvent.click(screen.getByRole('button', { name: /パパ・ママ（かんりがめん）/ }));
    const pinInput = await screen.findByPlaceholderText('親PINを入力');
    fireEvent.change(pinInput, { target: { value: '1234' } });
    fireEvent.click(screen.getByRole('button', { name: '親ダッシュボードを開く' }));

    await screen.findByText(/パパ・ママ専用 3層顕微鏡ダッシュボード/);
    const addInput = screen.getByPlaceholderText(/追加するお子さまの名前/);
    expect(document.activeElement).not.toBe(addInput);
  });

  it('falls back to ProfileSelector on reload when another tab changed server active_child_id', async () => {
    sessionStorage.setItem('fuwastudy_tab_selected_child_v1', CHILD_1.id);
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({
        children: [CHILD_1, CHILD_2],
        active_child_id: CHILD_2.id,
        child_id: CHILD_2.id,
        child_name: CHILD_2.name,
      }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('lavender'));

    render(<App />);

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    expect(sessionStorage.getItem('fuwastudy_tab_selected_child_v1')).toBeNull();
  });

  it('reloads active child reward before opening ParentDashboard after a partial switch failure', async () => {
    const child1Reward: RewardState = {
      ...makeReward('sky'),
      real_tickets: [
        {
          id: 't_c1',
          title: 'ひまりのアイス',
          required_crowns: 5,
          current_crowns: 1,
          redeemed: false,
        },
      ],
    };
    const child2Reward: RewardState = {
      ...makeReward('lavender'),
      real_tickets: [
        {
          id: 't_c2',
          title: 'そうたのえほん',
          required_crowns: 3,
          current_crowns: 0,
          redeemed: false,
        },
      ],
    };

    let rewardCall = 0;
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2], active_child_id: CHILD_1.id }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockImplementation(async () => {
      rewardCall += 1;
      if (rewardCall === 1) return child1Reward;
      if (rewardCall === 2) throw new Error('一時的な通信エラー');
      return child2Reward;
    });
    vi.spyOn(apiClient, 'switchActiveChild').mockResolvedValue(
      makeSession({
        children: [CHILD_1, CHILD_2],
        active_child_id: CHILD_2.id,
        child_id: CHILD_2.id,
        child_name: CHILD_2.name,
      }),
    );
    vi.spyOn(apiClient, 'verifyParentPin').mockResolvedValue(
      makeSession({
        children: [CHILD_1, CHILD_2],
        active_child_id: CHILD_2.id,
        child_id: CHILD_2.id,
        child_name: CHILD_2.name,
        parent_unlocked: true,
      }),
    );

    render(<App />);

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    fireEvent.click(screen.getByRole('button', { name: /そうた.*こあくま/ }));
    await screen.findByRole('alert');

    fireEvent.click(screen.getByRole('button', { name: /パパ・ママ（かんりがめん）/ }));
    const pinInput = await screen.findByPlaceholderText('親PINを入力');
    fireEvent.change(pinInput, { target: { value: '1234' } });
    fireEvent.click(screen.getByRole('button', { name: '親ダッシュボードを開く' }));

    await screen.findByText(/パパ・ママ専用 3層顕微鏡ダッシュボード（そうた）/);
    fireEvent.click(screen.getByRole('button', { name: /ご褒美・こえ・端末内キャラ/ }));
    await screen.findByText(/そうたのえほん/);
    expect(screen.queryByText(/ひまりのアイス/)).toBeNull();
  });

  it('does not treat failed lockParentPin as locked and prevents entering ProfileSelector on failure', async () => {
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2], parent_unlocked: true }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    vi.spyOn(apiClient, 'lockParentPin').mockRejectedValue(new Error('サーバー再ロックエラー'));

    render(<App />);

    await screen.findByText('サーバー再ロックエラー');
    expect(screen.queryByRole('heading', { name: 'だれが つかう？' })).toBeNull();
  });

  it('syncs server active_child_id even when tapping the locally active child card', async () => {
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2], active_child_id: CHILD_1.id }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));
    const switchSpy = vi
      .spyOn(apiClient, 'switchActiveChild')
      .mockResolvedValue(
        makeSession({ children: [CHILD_1, CHILD_2], active_child_id: CHILD_1.id }),
      );

    render(<App />);

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    fireEvent.click(screen.getByRole('button', { name: /ひまり.*そらいろ/ }));

    await screen.findByText(/ひまりの ふわスタおへや/);
    expect(switchSpy).toHaveBeenCalledWith(CHILD_1.id);
  });

  it('ignores stale theme response from previous child after switching to another child', async () => {
    const deferredTheme: { resolve: ((r: RewardState) => void) | null } = { resolve: null };
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2], active_child_id: CHILD_1.id }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    let rewardCall = 0;
    vi.spyOn(apiClient, 'getRewardState').mockImplementation(async () => {
      rewardCall += 1;
      if (rewardCall === 1) return { ...makeReward('sky'), stones: 60 };
      return { ...makeReward('lavender'), stones: 120 };
    });
    vi.spyOn(apiClient, 'switchActiveChild').mockResolvedValue(
      makeSession({
        children: [CHILD_1, CHILD_2],
        active_child_id: CHILD_2.id,
        child_id: CHILD_2.id,
        child_name: CHILD_2.name,
      }),
    );
    vi.spyOn(apiClient, 'updateRewardProfile').mockImplementation(
      () =>
        new Promise((resolve) => {
          deferredTheme.resolve = resolve;
        }),
    );

    sessionStorage.setItem('fuwastudy_tab_selected_child_v1', CHILD_1.id);
    render(<App />);

    await screen.findByText(/ひまりの ふわスタおへや/);
    fireEvent.click(screen.getByRole('button', { name: 'いちごミルク' }));

    fireEvent.click(screen.getByRole('button', { name: /ひまりのプロフィールをきりかえる/ }));
    await screen.findByRole('heading', { name: 'だれが つかう？' });
    fireEvent.click(screen.getByRole('button', { name: /そうた.*こあくま/ }));
    await screen.findByText(/そうたの ふわスタおへや/);
    expect(screen.getByText('120')).toBeTruthy();

    deferredTheme.resolve?.({ ...makeReward('pink'), stones: 777 });
    await waitFor(() => {
      expect(screen.getByText('120')).toBeTruthy();
    });
    expect(screen.queryByText('777')).toBeNull();
  });

  it('re-locks server session when loadActiveChildData fails after verifyParentPin succeeds', async () => {
    let rewardCall = 0;
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2], active_child_id: CHILD_1.id }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockImplementation(async () => {
      rewardCall += 1;
      if (rewardCall === 1) return makeReward('sky');
      throw new Error('データ取得失敗');
    });
    vi.spyOn(apiClient, 'switchActiveChild').mockResolvedValue(
      makeSession({
        children: [CHILD_1, CHILD_2],
        active_child_id: CHILD_2.id,
        child_id: CHILD_2.id,
        child_name: CHILD_2.name,
      }),
    );
    vi.spyOn(apiClient, 'verifyParentPin').mockResolvedValue(
      makeSession({
        children: [CHILD_1, CHILD_2],
        active_child_id: CHILD_2.id,
        child_id: CHILD_2.id,
        child_name: CHILD_2.name,
        parent_unlocked: true,
      }),
    );
    const lockSpy = vi.spyOn(apiClient, 'lockParentPin').mockResolvedValue(undefined);

    render(<App />);

    await screen.findByRole('heading', { name: 'だれが つかう？' });
    fireEvent.click(screen.getByRole('button', { name: /そうた.*こあくま/ }));
    await screen.findByRole('alert');

    fireEvent.click(screen.getByRole('button', { name: /パパ・ママ（かんりがめん）/ }));
    const pinInput = await screen.findByPlaceholderText('親PINを入力');
    fireEvent.change(pinInput, { target: { value: '1234' } });
    fireEvent.click(screen.getByRole('button', { name: '親ダッシュボードを開く' }));

    await screen.findByText('データ取得失敗');
    expect(lockSpy).toHaveBeenCalledTimes(1);
    expect(screen.queryByText(/パパ・ママ専用 3層顕微鏡ダッシュボード/)).toBeNull();
  });

  it('shows 4-8 digit PIN badge, reads child name without selecting, and stops speech on parent or child action', async () => {
    const speakSpy = vi.spyOn(audioLib, 'speakQuestion').mockResolvedValue(undefined);
    const stopSpy = vi.spyOn(audioLib, 'stopSpeaking').mockImplementation(() => undefined);
    const onSelectChild = vi.fn().mockResolvedValue(undefined);
    const onOpenParentDashboard = vi.fn().mockResolvedValue(undefined);
    render(
      <ProfileSelector
        childrenList={[CHILD_1, { ...CHILD_2, theme_id: 'sky', name: 'ゆうと' }]}
        onSelectChild={onSelectChild}
        onOpenParentDashboard={onOpenParentDashboard}
        onRequestAddChild={vi.fn()}
      />,
    );

    expect(screen.getByText('PIN 4〜8けた')).toBeTruthy();
    fireEvent.click(screen.getByRole('button', { name: 'ゆうとの なまえを きく' }));
    expect(onSelectChild).not.toHaveBeenCalled();
    expect(speakSpy).toHaveBeenCalledWith({ text: 'ゆうとの おへや', lang: 'ja-JP' });

    fireEvent.click(screen.getByRole('button', { name: /パパ・ママ（かんりがめん）/ }));
    await waitFor(() => {
      expect(onOpenParentDashboard).toHaveBeenCalledTimes(1);
    });
    expect(stopSpy).toHaveBeenCalledTimes(1);

    fireEvent.click(screen.getByRole('button', { name: /ひまり.*そらいろ/ }));
    await waitFor(() => {
      expect(onSelectChild).toHaveBeenCalledWith(CHILD_1.id);
    });
    expect(stopSpy).toHaveBeenCalledTimes(2);
  });

  it('pauses BGM scene while ParentGateModal is open from ProfileSelector and restores on cancel', async () => {
    const syncBgmSpy = vi.spyOn(bgmLib, 'syncBgmState');
    vi.spyOn(apiClient, 'getSession').mockResolvedValue(
      makeSession({ children: [CHILD_1, CHILD_2], active_child_id: CHILD_1.id }),
    );
    vi.spyOn(apiClient, 'getCurriculumTree').mockResolvedValue(makeTree());
    vi.spyOn(apiClient, 'getRewardState').mockResolvedValue(makeReward('sky'));

    render(<App />);
    await screen.findByRole('heading', { name: 'だれが つかう？' });
    await waitFor(() => {
      expect(syncBgmSpy).toHaveBeenLastCalledWith(
        expect.objectContaining({ scene: 'home', audioOff: false }),
      );
    });

    fireEvent.click(screen.getByRole('button', { name: /パパ・ママ（かんりがめん）/ }));
    await screen.findByPlaceholderText('親PINを入力');
    await waitFor(() => {
      expect(syncBgmSpy).toHaveBeenLastCalledWith(
        expect.objectContaining({ scene: null, audioOff: false }),
      );
    });

    fireEvent.click(screen.getByRole('button', { name: 'とじる' }));
    await waitFor(() => {
      expect(syncBgmSpy).toHaveBeenLastCalledWith(
        expect.objectContaining({ scene: 'home', audioOff: false }),
      );
    });
  });
});
