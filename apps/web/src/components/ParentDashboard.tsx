import { useEffect, useRef, useState } from 'react';
import type { AudioPreferences } from '../domain/audioVoice';
import { findActiveChild } from '../domain/childProfiles';
import { apiClient } from '../lib/apiClient';
import {
  type LocalCustomAsset,
  compressLocalAssetFile,
  saveLocalCustomAsset,
  validateLocalAssetFile,
} from '../lib/customAssets';
import type {
  ChildProfile,
  LineReportFrequency,
  LineReportPreviewResponse,
  ParentAnalyticsResponse,
  RealRewardTicket,
  RewardState,
  ThemeId,
} from '../types/api';
import { ParentAnalyticsTab, ParentHandwritingTab } from './ParentAnalyticsTab';
import { ParentChildSwitcher } from './ParentChildSwitcher';
import { ParentLineSettings } from './ParentLineSettings';
import { ParentSettingsTab } from './ParentSettingsTab';

interface ParentDashboardProps {
  childName: string;
  activeChildId: string;
  childrenList: ChildProfile[];
  timezone: string;
  dayRolloverHour: number;
  reward: RewardState;
  initialTickets: RealRewardTicket[];
  localAssets: LocalCustomAsset[];
  autoFocusAddChild?: boolean;
  audioPrefs?: AudioPreferences;
  onUpdateAudioPrefs?: (patch: Partial<AudioPreferences>) => void;
  onLocalAssetsChange: (assets: LocalCustomAsset[]) => void;
  onSwitchChild: (childId: string) => Promise<void>;
  onCreateChild: (name: string, themeId: ThemeId) => Promise<void>;
  onRenameChild: (childId: string, name: string) => Promise<void>;
  onTicketsSaved: () => void;
  onExit: () => void;
}

export function ParentDashboard({
  childName,
  activeChildId,
  childrenList,
  timezone,
  dayRolloverHour,
  reward,
  initialTickets,
  localAssets,
  autoFocusAddChild = false,
  audioPrefs,
  onUpdateAudioPrefs,
  onLocalAssetsChange,
  onSwitchChild,
  onCreateChild,
  onRenameChild,
  onTicketsSaved,
  onExit,
}: ParentDashboardProps) {
  const [tab, setTab] = useState<'analytics' | 'handwriting' | 'line' | 'settings'>('analytics');
  const [analytics, setAnalytics] = useState<ParentAnalyticsResponse | null>(null);
  const [lineData, setLineData] = useState<LineReportPreviewResponse | null>(null);
  const [savingLineFrequency, setSavingLineFrequency] = useState(false);
  const [sendingTestLine, setSendingTestLine] = useState(false);
  const [tickets, setTickets] = useState<RealRewardTicket[]>(initialTickets);
  const [newTicketTitle, setNewTicketTitle] = useState('');
  const [newTicketCrowns, setNewTicketCrowns] = useState(5);
  const [assetName, setAssetName] = useState('');
  const [assetKind, setAssetKind] = useState<'mascot' | 'sticker'>('mascot');
  const [statusMsg, setStatusMsg] = useState('');
  const [errorMsg, setErrorMsg] = useState('');
  const [loading, setLoading] = useState(true);
  const childEpochRef = useRef(0);
  const linePreviewEpochRef = useRef(0);
  const frequencyEpochRef = useRef(0);
  const frequencyCommittedEpochRef = useRef(0);
  const latestSavedFrequencyRef = useRef<LineReportFrequency | null>(null);
  const testSendEpochRef = useRef(0);

  useEffect(() => {
    setTickets(initialTickets);
  }, [initialTickets]);

  const mergeCommittedFrequency = (
    next: LineReportPreviewResponse,
    committedAtStart: number,
  ): LineReportPreviewResponse => {
    const committedFreq = latestSavedFrequencyRef.current;
    if (frequencyCommittedEpochRef.current !== committedAtStart && committedFreq) {
      return { ...next, frequency: committedFreq };
    }
    return next;
  };

  const commitLinePreview = (
    next: LineReportPreviewResponse,
    childEpoch: number,
    previewEpoch: number,
    committedAtStart: number,
  ): boolean => {
    if (childEpoch !== childEpochRef.current || previewEpoch !== linePreviewEpochRef.current) {
      return false;
    }
    setLineData(mergeCommittedFrequency(next, committedAtStart));
    return true;
  };

  useEffect(() => {
    let active = true;
    const childEpoch = ++childEpochRef.current;
    const previewEpoch = ++linePreviewEpochRef.current;
    const committedFreqAtStart = frequencyCommittedEpochRef.current;
    setLoading(true);
    setAnalytics(null);
    setLineData(null);
    setErrorMsg('');
    void activeChildId;
    Promise.all([apiClient.getParentAnalytics(), apiClient.getLineReportPreview()])
      .then(([a, l]) => {
        if (!active || childEpoch !== childEpochRef.current) return;
        setAnalytics(a);
        if (previewEpoch !== linePreviewEpochRef.current) return;
        const committedFreq = latestSavedFrequencyRef.current;
        setLineData(
          frequencyCommittedEpochRef.current !== committedFreqAtStart && committedFreq
            ? { ...l, frequency: committedFreq }
            : l,
        );
      })
      .catch((err) => {
        if (active) setErrorMsg(err instanceof Error ? err.message : '読み込みに失敗しました');
      })
      .finally(() => {
        if (active) setLoading(false);
      });
    return () => {
      active = false;
    };
  }, [activeChildId]);

  const handleSwitchChild = async (childId: string) => {
    setStatusMsg('');
    setErrorMsg('');
    await onSwitchChild(childId);
    const target = findActiveChild(childrenList, childId);
    setStatusMsg(`「${target?.name ?? 'お子さま'}」に切り替えました。`);
  };

  const handleCreateChild = async (name: string, themeId: ThemeId) => {
    setStatusMsg('');
    setErrorMsg('');
    await onCreateChild(name, themeId);
    setStatusMsg(`「${name}」を追加しました。上のボタンから切り替えできます。`);
  };

  const handleRenameChild = async (childId: string, name: string) => {
    setStatusMsg('');
    setErrorMsg('');
    await onRenameChild(childId, name);
    setStatusMsg(`お名前を「${name}」に変更しました。`);
    if (childId === activeChildId) {
      const childEpoch = childEpochRef.current;
      const previewEpoch = ++linePreviewEpochRef.current;
      const committedFreqAtStart = frequencyCommittedEpochRef.current;
      void apiClient
        .getLineReportPreview()
        .then((nextLine) => {
          commitLinePreview(nextLine, childEpoch, previewEpoch, committedFreqAtStart);
        })
        .catch(() => undefined);
    }
  };

  const handleChangeLineFrequency = async (frequency: LineReportFrequency) => {
    setStatusMsg('');
    setErrorMsg('');
    setSavingLineFrequency(true);
    const freqEpoch = ++frequencyEpochRef.current;
    try {
      const updated = await apiClient.updateLineReportSettings(frequency);
      if (freqEpoch === frequencyEpochRef.current) {
        frequencyCommittedEpochRef.current += 1;
        latestSavedFrequencyRef.current = updated.frequency;
        setLineData((prev) => (prev ? { ...prev, frequency: updated.frequency } : prev));
      }
      setStatusMsg('LINEレポートの配信頻度を更新しました。');
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '配信頻度の更新に失敗しました');
    } finally {
      if (freqEpoch === frequencyEpochRef.current) {
        setSavingLineFrequency(false);
      }
    }
  };

  const fetchAndCommitLinePreview = async (
    childEpoch: number,
    committedAtStart: number,
  ): Promise<boolean> => {
    const previewEpoch = ++linePreviewEpochRef.current;
    const updated = await apiClient.getLineReportPreview();
    return commitLinePreview(updated, childEpoch, previewEpoch, committedAtStart);
  };

  const isCurrentTestSend = (childEpoch: number, testEpoch: number) =>
    childEpoch === childEpochRef.current && testEpoch === testSendEpochRef.current;

  const performTestLineSend = async (
    childEpoch: number,
    testEpoch: number,
    committedFreqAtStart: number,
  ) => {
    await apiClient.sendTestLineReport();
    if (!isCurrentTestSend(childEpoch, testEpoch)) return;
    await fetchAndCommitLinePreview(childEpoch, committedFreqAtStart);
    if (isCurrentTestSend(childEpoch, testEpoch)) {
      setStatusMsg('LINEレポートのテスト送信（未設定時はプレビュー保存）を完了しました。');
    }
  };

  const handleSendTestLine = async () => {
    if (sendingTestLine) return;
    setStatusMsg('');
    setErrorMsg('');
    setSendingTestLine(true);
    const childEpoch = childEpochRef.current;
    const testEpoch = ++testSendEpochRef.current;
    const committedFreqAtStart = frequencyCommittedEpochRef.current;
    try {
      await performTestLineSend(childEpoch, testEpoch, committedFreqAtStart);
    } catch (err) {
      if (isCurrentTestSend(childEpoch, testEpoch)) {
        setErrorMsg(err instanceof Error ? err.message : '送信に失敗しました');
      }
    } finally {
      if (testEpoch === testSendEpochRef.current) {
        setSendingTestLine(false);
      }
    }
  };

  const handleAddTicket = async () => {
    if (!newTicketTitle.trim()) return;
    setStatusMsg('');
    setErrorMsg('');
    try {
      const next: RealRewardTicket[] = [
        ...tickets,
        {
          id: `rt_${Date.now()}`,
          title: newTicketTitle.trim(),
          required_crowns: Math.max(1, newTicketCrowns),
          current_crowns: 0,
          redeemed: false,
        },
      ];
      const saved = await apiClient.saveRealTickets(next);
      setTickets(saved);
      setNewTicketTitle('');
      onTicketsSaved();
      setStatusMsg('ご褒美チケットを保存しました。');
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '保存に失敗しました');
    }
  };

  const handleRemoveTicket = async (id: string) => {
    setStatusMsg('');
    setErrorMsg('');
    try {
      const next = tickets.filter((t) => t.id !== id);
      const saved = await apiClient.saveRealTickets(next);
      setTickets(saved);
      onTicketsSaved();
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '削除に失敗しました');
    }
  };

  const handleUploadLocalAsset = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    setStatusMsg('');
    setErrorMsg('');

    const validationErr = validateLocalAssetFile(file);
    if (validationErr) {
      setErrorMsg(validationErr);
      return;
    }

    try {
      const dataUrl = await compressLocalAssetFile(file);
      const updated = await saveLocalCustomAsset({
        id: `local_${Date.now()}`,
        kind: assetKind,
        name: assetName.trim() || file.name.replace(/\.[^.]+$/, ''),
        dataUrl,
        active: assetKind === 'mascot',
        createdAt: new Date().toISOString(),
      });
      onLocalAssetsChange(updated);
      setAssetName('');
      setStatusMsg('この端末内（IndexedDB）のみに保存しました。サーバーへは送信されていません。');
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '端末内への保存に失敗しました');
    }
  };

  return (
    <div className="min-h-screen bg-slate-50 text-slate-800 pb-16">
      <header className="bg-white border-b border-slate-200 sticky top-0 z-20">
        <div className="max-w-6xl mx-auto px-4 py-3 flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-lg sm:text-xl font-black text-slate-900">
              🔬 パパ・ママ専用 3層顕微鏡ダッシュボード（{childName}）
            </h1>
            <p className="text-xs text-slate-500">
              練習クリアと自力マスターを分離し、反応時間ギャップ・混同ペア・PDCA履歴を可視化
            </p>
          </div>
          <button
            type="button"
            onClick={onExit}
            className="px-4 py-2 rounded-xl bg-slate-900 text-white font-bold text-sm cursor-pointer"
          >
            🔒 ロックして『だれがつかう？』へ
          </button>
        </div>

        <div className="max-w-6xl mx-auto px-4 pb-2 flex gap-2 overflow-x-auto">
          {(
            [
              ['analytics', '📊 3層分析＆ボトルネック'],
              ['handwriting', '✍️ 手書きギャラリー'],
              ['line', '💬 家族LINEレポート'],
              ['settings', '⚙️ ご褒美・こえ・端末内キャラ'],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => setTab(key)}
              className={`px-4 py-2 rounded-xl text-sm font-bold whitespace-nowrap cursor-pointer ${
                tab === key
                  ? 'bg-indigo-600 text-white'
                  : 'bg-slate-100 text-slate-700 hover:bg-slate-200'
              }`}
            >
              {label}
            </button>
          ))}
        </div>
      </header>

      <main className="max-w-6xl mx-auto px-4 mt-6 flex flex-col gap-6">
        <ParentChildSwitcher
          childrenList={childrenList}
          activeChildId={activeChildId}
          timezone={timezone}
          dayRolloverHour={dayRolloverHour}
          autoFocusAddForm={autoFocusAddChild}
          onSwitchChild={handleSwitchChild}
          onCreateChild={handleCreateChild}
          onRenameChild={handleRenameChild}
        />

        {statusMsg && (
          <div className="rounded-2xl bg-emerald-50 border border-emerald-200 px-4 py-3 text-sm font-bold text-emerald-800">
            {statusMsg}
          </div>
        )}
        {errorMsg && (
          <div className="rounded-2xl bg-rose-50 border border-rose-200 px-4 py-3 text-sm font-bold text-rose-800">
            {errorMsg}
          </div>
        )}

        {loading && (
          <div className="text-center py-12 font-bold text-slate-500">分析データを読み込み中…</div>
        )}

        {!loading && analytics && tab === 'analytics' && (
          <ParentAnalyticsTab analytics={analytics} reward={reward} />
        )}

        {!loading && analytics && tab === 'handwriting' && (
          <ParentHandwritingTab analytics={analytics} />
        )}

        {!loading && lineData && tab === 'line' && (
          <ParentLineSettings
            lineData={lineData}
            savingFrequency={savingLineFrequency}
            sendingTestLine={sendingTestLine}
            onChangeFrequency={handleChangeLineFrequency}
            onSendTestLine={handleSendTestLine}
          />
        )}

        {!loading && tab === 'settings' && (
          <ParentSettingsTab
            tickets={tickets}
            newTicketTitle={newTicketTitle}
            newTicketCrowns={newTicketCrowns}
            assetKind={assetKind}
            assetName={assetName}
            localAssets={localAssets}
            audioPrefs={audioPrefs}
            onUpdateAudioPrefs={onUpdateAudioPrefs}
            onNewTicketTitleChange={setNewTicketTitle}
            onNewTicketCrownsChange={setNewTicketCrowns}
            onAddTicket={handleAddTicket}
            onRemoveTicket={handleRemoveTicket}
            onAssetKindChange={setAssetKind}
            onAssetNameChange={setAssetName}
            onUploadLocalAsset={handleUploadLocalAsset}
            onLocalAssetsChange={onLocalAssetsChange}
            onError={setErrorMsg}
          />
        )}
      </main>
    </div>
  );
}
