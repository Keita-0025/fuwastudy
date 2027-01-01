import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { ParentDashboard } from '../components/ParentDashboard';
import { ParentSettingsTab } from '../components/ParentSettingsTab';
import { apiClient } from '../lib/apiClient';
import { saveLocalCustomAsset } from '../lib/customAssets';
import type { LineReportPreviewResponse, ParentAnalyticsResponse, RewardState } from '../types/api';

describe('ParentDashboard and ParentSettingsTab regression fixes', () => {
  afterEach(() => {
    cleanup();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  it('clears previous error when retrying local asset activation or deletion', async () => {
    const mascotAsset = {
      id: 'local_retry_1',
      kind: 'mascot' as const,
      name: 'リトライキャラ',
      dataUrl: 'data:image/png;base64,iVBORw0KGgo=',
      active: false,
      createdAt: '2026-12-27T00:00:00Z',
    };
    await saveLocalCustomAsset(mascotAsset);

    const onError = vi.fn();
    const onLocalAssetsChange = vi.fn();
    render(
      <ParentSettingsTab
        tickets={[]}
        newTicketTitle=""
        newTicketCrowns={5}
        assetKind="mascot"
        assetName=""
        localAssets={[mascotAsset]}
        onNewTicketTitleChange={vi.fn()}
        onNewTicketCrownsChange={vi.fn()}
        onAddTicket={vi.fn().mockResolvedValue(undefined)}
        onRemoveTicket={vi.fn().mockResolvedValue(undefined)}
        onAssetKindChange={vi.fn()}
        onAssetNameChange={vi.fn()}
        onUploadLocalAsset={vi.fn().mockResolvedValue(undefined)}
        onLocalAssetsChange={onLocalAssetsChange}
        onError={onError}
      />,
    );

    const originalSetItem = Storage.prototype.setItem;
    let shouldFail = true;
    vi.spyOn(Storage.prototype, 'setItem').mockImplementation(function (
      this: Storage,
      key: string,
      value: string,
    ) {
      if (shouldFail) {
        throw new Error('storage busy');
      }
      return originalSetItem.call(this, key, value);
    });

    fireEvent.click(screen.getByRole('button', { name: '使う' }));
    await waitFor(() => {
      expect(onError).toHaveBeenLastCalledWith('storage busy');
    });

    shouldFail = false;
    fireEvent.click(screen.getByRole('button', { name: '使う' }));
    await waitFor(() => {
      expect(onLocalAssetsChange).toHaveBeenCalledTimes(1);
    });
    expect(onError).toHaveBeenLastCalledWith('');

    shouldFail = true;
    fireEvent.click(screen.getByRole('button', { name: '削除' }));
    await waitFor(() => {
      expect(onError).toHaveBeenLastCalledWith('storage busy');
    });

    shouldFail = false;
    fireEvent.click(screen.getByRole('button', { name: '削除' }));
    await waitFor(() => {
      expect(onLocalAssetsChange).toHaveBeenCalledTimes(2);
    });
    expect(onError).toHaveBeenLastCalledWith('');
  });

  it('preserves saved LINE frequency update when concurrent test send starts and fails', async () => {
    const emptyAnalytics: ParentAnalyticsResponse = {
      layer_heatmap: [],
      skill_stats: [],
      latency_gaps: [],
      confusion_pairs: [],
      pdca_history: [],
      handwriting_gallery: [],
      two_month_goals: [],
    };
    const initialLine: LineReportPreviewResponse = {
      frequency: 'daily',
      preview: {
        id: 'rep_race_1',
        child_id: 'c1',
        date: '2026-12-27',
        trigger_source: 'manual',
        delivery_mode: 'preview_stub',
        status: 'preview',
        highlights: 'きょうは 3もん チャレンジしました！',
        best_handwriting_url: '',
        best_handwriting_char: '',
        trying_now: 'つぎの ステージに ちょうせんちゅう！',
        parent_url: 'https://fuwastudy.example.com/?parent=1',
        message_text: '【ふわスタ きょうの ひまり レポート】',
        created_at: '2026-12-27T10:00:00Z',
      },
      history: [],
    };
    const emptyReward: RewardState = {
      stones: 0,
      shards: 0,
      gacha_tickets: 0,
      pity_counter: 0,
      login_streak: 0,
      total_login_days: 0,
      max_login_streak: 0,
      claimed_today: false,
      claimed_login_milestones: [],
      claimed_learning_milestones: [],
      learning_milestones: [],
      daily_practice_stones_earned: 0,
      daily_practice_stones_limit: 50,
      theme_id: 'sky',
      equipped_accessories: [],
      room_furniture: [],
      owned_item_ids: [],
      catalog: [],
      sticker_placements: [],
      letters: [],
      real_tickets: [],
    };

    const deferred: { resolve: ((val: { frequency: 'off' }) => void) | null } = { resolve: null };
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(emptyAnalytics);
    vi.spyOn(apiClient, 'getLineReportPreview').mockResolvedValue(initialLine);
    const updateSpy = vi.spyOn(apiClient, 'updateLineReportSettings').mockImplementation(
      (freq) =>
        new Promise((resolve) => {
          if (freq === 'off') {
            deferred.resolve = resolve;
          } else {
            resolve({ frequency: freq });
          }
        }),
    );
    vi.spyOn(apiClient, 'sendTestLineReport').mockRejectedValue(new Error('test send failed'));

    render(
      <ParentDashboard
        childName="ひまり"
        activeChildId="c1"
        childrenList={[
          {
            id: 'c1',
            family_id: 'fam1',
            name: 'ひまり',
            theme_id: 'sky',
            started_at: '2026-12-01T00:00:00Z',
            created_at: '2026-12-01T00:00:00Z',
          },
        ]}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        reward={emptyReward}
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
    const offButton = await screen.findByRole('button', { name: /オフ/ });
    const dailyButton = screen.getByRole('button', { name: /毎日決まった時刻/ });
    expect(dailyButton.getAttribute('aria-pressed')).toBe('true');
    expect(offButton.getAttribute('aria-pressed')).toBe('false');

    fireEvent.click(offButton);
    fireEvent.click(screen.getByRole('button', { name: /📤 手動テスト送信/ }));

    await screen.findByText('test send failed');

    deferred.resolve?.({ frequency: 'off' });

    await waitFor(() => {
      expect(offButton.getAttribute('aria-pressed')).toBe('true');
      expect(dailyButton.getAttribute('aria-pressed')).toBe('false');
    });

    fireEvent.click(dailyButton);
    await waitFor(() => {
      expect(updateSpy).toHaveBeenCalledWith('daily');
    });
  });

  it('does not revert committed frequency when concurrent test-send preview resolves later with stale frequency', async () => {
    const emptyAnalytics: ParentAnalyticsResponse = {
      layer_heatmap: [],
      skill_stats: [],
      latency_gaps: [],
      confusion_pairs: [],
      pdca_history: [],
      handwriting_gallery: [],
      two_month_goals: [],
    };
    const staleLine: LineReportPreviewResponse = {
      frequency: 'daily',
      preview: {
        id: 'rep_race_2',
        child_id: 'c1',
        date: '2026-12-27',
        trigger_source: 'manual',
        delivery_mode: 'preview_stub',
        status: 'preview',
        highlights: 'きょうは 3もん チャレンジしました！',
        best_handwriting_url: '',
        best_handwriting_char: '',
        trying_now: 'つぎの ステージに ちょうせんちゅう！',
        parent_url: 'https://fuwastudy.example.com/?parent=1',
        message_text: '【ふわスタ きょうの ひまり レポート】',
        created_at: '2026-12-27T10:00:00Z',
      },
      history: [],
    };
    const emptyReward: RewardState = {
      stones: 0,
      shards: 0,
      gacha_tickets: 0,
      pity_counter: 0,
      login_streak: 0,
      total_login_days: 0,
      max_login_streak: 0,
      claimed_today: false,
      claimed_login_milestones: [],
      claimed_learning_milestones: [],
      learning_milestones: [],
      daily_practice_stones_earned: 0,
      daily_practice_stones_limit: 50,
      theme_id: 'sky',
      equipped_accessories: [],
      room_furniture: [],
      owned_item_ids: [],
      catalog: [],
      sticker_placements: [],
      letters: [],
      real_tickets: [],
    };

    const deferredFreq: { resolve: ((val: { frequency: 'off' }) => void) | null } = {
      resolve: null,
    };
    const deferredPreview: { resolve: ((val: LineReportPreviewResponse) => void) | null } = {
      resolve: null,
    };
    let previewCallCount = 0;
    vi.spyOn(apiClient, 'getParentAnalytics').mockResolvedValue(emptyAnalytics);
    vi.spyOn(apiClient, 'getLineReportPreview').mockImplementation(() => {
      previewCallCount += 1;
      if (previewCallCount === 1) {
        return Promise.resolve(staleLine);
      }
      return new Promise((resolve) => {
        deferredPreview.resolve = resolve;
      });
    });
    vi.spyOn(apiClient, 'updateLineReportSettings').mockImplementation(
      () =>
        new Promise((resolve) => {
          deferredFreq.resolve = resolve as (val: { frequency: 'off' }) => void;
        }),
    );
    vi.spyOn(apiClient, 'sendTestLineReport').mockResolvedValue(staleLine.preview);

    render(
      <ParentDashboard
        childName="ひまり"
        activeChildId="c1"
        childrenList={[
          {
            id: 'c1',
            family_id: 'fam1',
            name: 'ひまり',
            theme_id: 'sky',
            started_at: '2026-12-01T00:00:00Z',
            created_at: '2026-12-01T00:00:00Z',
          },
        ]}
        timezone="Asia/Tokyo"
        dayRolloverHour={4}
        reward={emptyReward}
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
    const offButton = await screen.findByRole('button', { name: /オフ/ });
    const dailyButton = screen.getByRole('button', { name: /毎日決まった時刻/ });

    fireEvent.click(offButton);
    fireEvent.click(screen.getByRole('button', { name: /📤 手動テスト送信/ }));
    await waitFor(() => {
      expect(deferredPreview.resolve).not.toBeNull();
    });

    deferredFreq.resolve?.({ frequency: 'off' });
    await waitFor(() => {
      expect(offButton.getAttribute('aria-pressed')).toBe('true');
    });

    deferredPreview.resolve?.({
      ...staleLine,
      preview: { ...staleLine.preview, message_text: '更新後プレビュー本文' },
    });

    await screen.findByText('更新後プレビュー本文');
    expect(offButton.getAttribute('aria-pressed')).toBe('true');
    expect(dailyButton.getAttribute('aria-pressed')).toBe('false');
  });
});
