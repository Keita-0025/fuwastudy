import { useEffect, useState } from 'react';
import { findActiveChild } from '../domain/childProfiles';
import { apiClient } from '../lib/apiClient';
import {
  type LocalCustomAsset,
  deleteLocalCustomAsset,
  readFileAsDataURL,
  saveLocalCustomAsset,
  setActiveLocalMascot,
  validateLocalAssetFile,
} from '../lib/customAssets';
import type {
  ChildProfile,
  LineReportPreviewResponse,
  ParentAnalyticsResponse,
  RealRewardTicket,
  RewardState,
  ThemeId,
} from '../types/api';
import { ParentChildSwitcher } from './ParentChildSwitcher';
import { ParentRewardSummary } from './ParentRewardSummary';

interface ParentDashboardProps {
  childName: string;
  activeChildId: string;
  childrenList: ChildProfile[];
  timezone: string;
  dayRolloverHour: number;
  reward: RewardState;
  initialTickets: RealRewardTicket[];
  localAssets: LocalCustomAsset[];
  onLocalAssetsChange: (assets: LocalCustomAsset[]) => void;
  onSwitchChild: (childId: string) => Promise<void>;
  onCreateChild: (name: string, themeId: ThemeId) => Promise<void>;
  onTicketsSaved: () => void;
  onExit: () => void;
}

function getSkillStatusStyle(status: 'automated' | 'hesitant' | 'unmastered'): {
  badgeClass: string;
  label: string;
} {
  switch (status) {
    case 'automated':
      return { badgeClass: 'bg-emerald-100 text-emerald-800', label: '自動化' };
    case 'hesitant':
      return { badgeClass: 'bg-amber-100 text-amber-800', label: '迷いあり' };
    case 'unmastered':
      return { badgeClass: 'bg-slate-200 text-slate-700', label: '未習得' };
  }
}

function AnalyticsTab({
  analytics,
  reward,
}: {
  analytics: ParentAnalyticsResponse;
  reward: RewardState;
}) {
  return (
    <>
      <ParentRewardSummary reward={reward} />

      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm">
        <h2 className="font-black text-slate-900 mb-3">🎯 親の裏目安（最初の2ヶ月ゴール進捗）</h2>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
          {analytics.two_month_goals.map((g) => (
            <div key={g.id} className="rounded-xl bg-slate-50 p-3.5 border border-slate-200">
              <div className="text-xs font-bold text-slate-600 mb-1">{g.label}</div>
              <div className="flex items-baseline justify-between mb-2">
                <span className="text-2xl font-black text-indigo-600">{g.percent}%</span>
                <span className="text-xs font-bold text-slate-500">
                  {g.current} / {g.target}
                </span>
              </div>
              <div className="h-2 rounded-full bg-slate-200 overflow-hidden">
                <div style={{ width: `${g.percent}%` }} className="h-full bg-indigo-500" />
              </div>
            </div>
          ))}
        </div>
      </section>

      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm">
        <h2 className="font-black text-slate-900 mb-3">
          🧬 3層ヒートマップ（練習クリア vs 自力マスター分離）
        </h2>
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4">
          {analytics.layer_heatmap.map((lh) => (
            <div
              key={lh.layer}
              className="rounded-2xl p-4 border-2 border-indigo-100 bg-indigo-50/40"
            >
              <div className="font-black text-slate-900 text-sm mb-2">{lh.name}</div>
              <div className="grid grid-cols-2 gap-2 text-xs">
                <div className="bg-white rounded-xl p-2.5">
                  <div className="text-slate-500">練習クリア🌱</div>
                  <div className="text-lg font-black text-emerald-600">
                    {lh.practice_cleared} / {lh.total_skills}
                  </div>
                </div>
                <div className="bg-white rounded-xl p-2.5">
                  <div className="text-slate-500">自力マスター👑</div>
                  <div className="text-lg font-black text-amber-600">
                    {lh.self_mastered} / {lh.total_skills}
                  </div>
                </div>
                <div className="bg-white rounded-xl p-2.5">
                  <div className="text-slate-500">正答率</div>
                  <div className="text-base font-black text-slate-800">{lh.accuracy_pct}%</div>
                </div>
                <div className="bg-white rounded-xl p-2.5">
                  <div className="text-slate-500">平均反応時間</div>
                  <div className="text-base font-black text-slate-800">
                    {(lh.avg_response_ms / 1000).toFixed(1)}秒
                  </div>
                </div>
              </div>
            </div>
          ))}
        </div>
      </section>

      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm">
          <h2 className="font-black text-slate-900 mb-3">
            ⏱️ 反応時間ギャップ検出（指依存などの自動抽出）
          </h2>
          {analytics.latency_gaps.length === 0 ? (
            <p className="text-sm text-slate-500">
              大きな反応時間ギャップはまだ検出されていません。
            </p>
          ) : (
            analytics.latency_gaps.map((gap) => (
              <div
                key={`${gap.subject_id}-${gap.title}-${gap.fast_label}-${gap.slow_label}`}
                className="rounded-xl bg-amber-50 border border-amber-200 p-4 flex flex-col gap-2"
              >
                <div className="font-black text-amber-900 text-sm">{gap.title}</div>
                <div className="flex items-center gap-4 text-sm font-bold">
                  <span className="px-3 py-1 rounded-lg bg-white text-emerald-700">
                    {gap.fast_label}: {(gap.fast_ms / 1000).toFixed(1)}秒
                  </span>
                  <span className="px-3 py-1 rounded-lg bg-white text-rose-700">
                    {gap.slow_label}: {(gap.slow_ms / 1000).toFixed(1)}秒（{gap.ratio}倍）
                  </span>
                </div>
                <p className="text-xs text-amber-900 leading-relaxed">{gap.insight}</p>
              </div>
            ))
          )}
        </section>

        <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm">
          <h2 className="font-black text-slate-900 mb-3">
            🔀 混同ペアマトリクス（ぬ↔め / B↔D 等）
          </h2>
          {analytics.confusion_pairs.length === 0 ? (
            <p className="text-sm text-slate-500">混同ペアはまだ記録されていません。</p>
          ) : (
            <div className="flex flex-wrap gap-2">
              {analytics.confusion_pairs.map((cp) => (
                <div
                  key={`${cp.subject_id}-${cp.expected}-${cp.confused_with}`}
                  className="px-3.5 py-2 rounded-xl bg-rose-50 border border-rose-200 text-rose-900 font-bold text-sm flex items-center gap-2"
                >
                  <span>
                    「{cp.expected}」↔「{cp.confused_with}」
                  </span>
                  <span className="px-2 py-0.5 rounded-full bg-rose-500 text-white text-xs">
                    {cp.count}回
                  </span>
                </div>
              ))}
            </div>
          )}
        </section>
      </div>

      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm overflow-x-auto">
        <h2 className="font-black text-slate-900 mb-3">🔬 最小スキル別テーブル</h2>
        <table className="w-full text-sm text-left">
          <thead className="text-xs text-slate-500 border-b border-slate-200">
            <tr>
              <th className="py-2 pr-3">スキル</th>
              <th className="py-2 px-3">層</th>
              <th className="py-2 px-3">正答率</th>
              <th className="py-2 px-3">反応秒数</th>
              <th className="py-2 px-3">練習🌱 / 自力👑</th>
              <th className="py-2 pl-3">状態</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-slate-100">
            {analytics.skill_stats.slice(0, 20).map((st) => {
              const statusStyle = getSkillStatusStyle(st.status);
              return (
                <tr key={st.skill_id}>
                  <td className="py-2.5 pr-3 font-bold">{st.label}</td>
                  <td className="py-2.5 px-3">層{st.layer}</td>
                  <td className="py-2.5 px-3 font-bold">{st.accuracy_pct}%</td>
                  <td className="py-2.5 px-3">{(st.avg_response_ms / 1000).toFixed(2)}s</td>
                  <td className="py-2.5 px-3">
                    {st.practice_cleared ? '🌱' : '—'} / {st.self_mastered ? '👑' : '—'}
                  </td>
                  <td className="py-2.5 pl-3">
                    <span
                      className={`px-2.5 py-0.5 rounded-full text-xs font-bold ${statusStyle.badgeClass}`}
                    >
                      {statusStyle.label}
                    </span>
                  </td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </section>

      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm">
        <h2 className="font-black text-slate-900 mb-3">
          🔁 PDCA 履歴（つまずき → 攻略 → リベンジ結果）
        </h2>
        {analytics.pdca_history.length === 0 ? (
          <p className="text-sm text-slate-500">PDCA履歴はまだありません。</p>
        ) : (
          <div className="flex flex-col gap-2">
            {analytics.pdca_history.map((h) => (
              <div
                key={h.id}
                className="rounded-xl bg-slate-50 border border-slate-200 px-4 py-3 flex flex-wrap items-center justify-between gap-2 text-sm"
              >
                <div className="font-bold text-slate-800">
                  {h.skill_label}
                  <span className="ml-2 text-xs text-slate-500">
                    ({h.discovery_type || 'discovery'})
                  </span>
                </div>
                <div className="flex items-center gap-2 text-xs font-bold">
                  <span
                    className={`px-2.5 py-1 rounded-full ${
                      h.revenge_passed
                        ? 'bg-emerald-100 text-emerald-800'
                        : 'bg-amber-100 text-amber-800'
                    }`}
                  >
                    {h.revenge_passed ? '🔥 リベンジ突破' : '🔍 攻略待ち'}
                  </span>
                  {h.mastered_at && (
                    <span className="px-2.5 py-1 rounded-full bg-purple-100 text-purple-800">
                      👑 翌日マスター
                    </span>
                  )}
                </div>
              </div>
            ))}
          </div>
        )}
      </section>
    </>
  );
}

function HandwritingTab({ analytics }: { analytics: ParentAnalyticsResponse }) {
  return (
    <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm">
      <h2 className="font-black text-slate-900 mb-3">✍️ 手書き文字の履歴ギャラリー</h2>
      {analytics.handwriting_gallery.length === 0 ? (
        <p className="text-sm text-slate-500">まだ手書きの記録がありません。</p>
      ) : (
        <div className="grid grid-cols-2 sm:grid-cols-3 md:grid-cols-4 gap-4">
          {analytics.handwriting_gallery.map((hw) => (
            <div
              key={hw.id}
              className="rounded-2xl border border-slate-200 p-3 flex flex-col items-center gap-2"
            >
              {hw.image_url ? (
                <img
                  src={hw.image_url}
                  alt={hw.target_char}
                  className="w-36 h-36 object-contain rounded-xl bg-pink-50"
                />
              ) : (
                <div className="w-36 h-36 rounded-xl bg-pink-50 flex items-center justify-center text-5xl font-black text-pink-500">
                  {hw.target_char}
                </div>
              )}
              <div className="text-sm font-black">
                「{hw.target_char}」 {hw.score}点 {hw.passed ? '🌸' : ''}
              </div>
            </div>
          ))}
        </div>
      )}
    </section>
  );
}

function LineReportTab({
  lineData,
  onSendTestLine,
}: {
  lineData: LineReportPreviewResponse;
  onSendTestLine: () => Promise<void>;
}) {
  return (
    <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <h2 className="font-black text-slate-900">
            💬 家族LINEグループ 自動レポートプレビュー（2層分離）
          </h2>
          <p className="text-xs text-slate-500">
            子どもが覗いても傷つかないポジティブ構成のみを送信し、生データ分析は親PIN保護のこの画面のみに留めます。
          </p>
        </div>
        <button
          type="button"
          onClick={() => void onSendTestLine()}
          className="px-5 py-2.5 rounded-xl bg-emerald-600 text-white font-black text-sm shadow cursor-pointer"
        >
          📤 手動テスト送信（{lineData.preview.delivery_mode}）
        </button>
      </div>

      <div className="rounded-2xl bg-[#7494c0]/20 p-5 border border-slate-200 max-w-lg">
        <div className="bg-white rounded-2xl p-4 shadow-sm whitespace-pre-wrap text-sm leading-relaxed font-medium text-slate-800">
          {lineData.preview.message_text}
        </div>
        {lineData.preview.best_handwriting_url && (
          <div className="mt-3 bg-white rounded-2xl p-3 inline-flex flex-col items-center gap-1 shadow-sm">
            <img
              src={lineData.preview.best_handwriting_url}
              alt={lineData.preview.best_handwriting_char}
              className="w-36 h-36 object-contain rounded-xl"
            />
            <span className="text-xs font-bold text-slate-600">
              ✍️ 今日いちばん上手な手書き「{lineData.preview.best_handwriting_char}」
            </span>
          </div>
        )}
      </div>
    </section>
  );
}

function SettingsTab({
  tickets,
  newTicketTitle,
  newTicketCrowns,
  assetKind,
  assetName,
  localAssets,
  onNewTicketTitleChange,
  onNewTicketCrownsChange,
  onAddTicket,
  onRemoveTicket,
  onAssetKindChange,
  onAssetNameChange,
  onUploadLocalAsset,
  onLocalAssetsChange,
}: {
  tickets: RealRewardTicket[];
  newTicketTitle: string;
  newTicketCrowns: number;
  assetKind: 'mascot' | 'sticker';
  assetName: string;
  localAssets: LocalCustomAsset[];
  onNewTicketTitleChange: (value: string) => void;
  onNewTicketCrownsChange: (value: number) => void;
  onAddTicket: () => Promise<void>;
  onRemoveTicket: (id: string) => Promise<void>;
  onAssetKindChange: (value: 'mascot' | 'sticker') => void;
  onAssetNameChange: (value: string) => void;
  onUploadLocalAsset: (e: React.ChangeEvent<HTMLInputElement>) => Promise<void>;
  onLocalAssetsChange: (assets: LocalCustomAsset[]) => void;
}) {
  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
        <h2 className="font-black text-slate-900">🎟️ リアルご褒美チケット設定</h2>
        <div className="flex flex-col gap-2">
          {tickets.map((t) => (
            <div
              key={t.id}
              className="flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 border"
            >
              <div>
                <div className="font-bold text-sm">{t.title}</div>
                <div className="text-xs text-slate-500">必要おうかん：{t.required_crowns}こ</div>
              </div>
              <button
                type="button"
                onClick={() => void onRemoveTicket(t.id)}
                className="text-xs font-bold text-rose-600 cursor-pointer"
              >
                削除
              </button>
            </div>
          ))}
        </div>
        <div className="flex flex-wrap gap-2">
          <input
            type="text"
            value={newTicketTitle}
            onChange={(e) => onNewTicketTitleChange(e.target.value)}
            placeholder="例：週末にパフェを食べに行く"
            className="flex-1 min-w-44 px-3 py-2 rounded-xl border border-slate-300 text-sm"
          />
          <input
            type="number"
            min={1}
            max={100}
            value={newTicketCrowns}
            onChange={(e) => onNewTicketCrownsChange(Number(e.target.value))}
            className="w-20 px-3 py-2 rounded-xl border border-slate-300 text-sm"
          />
          <button
            type="button"
            onClick={() => void onAddTicket()}
            className="px-4 py-2 rounded-xl bg-indigo-600 text-white font-bold text-sm cursor-pointer"
          >
            追加
          </button>
        </div>
      </section>

      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
        <div>
          <h2 className="font-black text-slate-900">
            🖼️ 端末内カスタムキャラ＆シール登録（サーバー非送信）
          </h2>
          <p className="text-xs text-slate-500 mt-1">
            選んだ画像は <strong>この端末の IndexedDB のみ</strong>
            に保存され、サーバーへは一切送信されません（PNG/JPEG/WebP・5MB以下）。
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <select
            value={assetKind}
            onChange={(e) => onAssetKindChange(e.target.value as 'mascot' | 'sticker')}
            className="px-3 py-2 rounded-xl border border-slate-300 text-sm font-bold"
          >
            <option value="mascot">主役キャラとして使う</option>
            <option value="sticker">シール帳のシールとして使う</option>
          </select>
          <input
            type="text"
            value={assetName}
            onChange={(e) => onAssetNameChange(e.target.value)}
            placeholder="なまえ（例：うちの子キャラ）"
            className="flex-1 px-3 py-2 rounded-xl border border-slate-300 text-sm"
          />
        </div>

        <label className="inline-flex items-center justify-center px-4 py-3 rounded-xl border-2 border-dashed border-indigo-300 bg-indigo-50/50 text-indigo-700 font-bold text-sm cursor-pointer">
          <span>📁 ローカル画像を選んで端末内に登録</span>
          <input
            type="file"
            accept="image/png,image/jpeg,image/webp"
            onChange={(e) => void onUploadLocalAsset(e)}
            className="hidden"
          />
        </label>

        <div className="flex flex-col gap-2">
          {localAssets.map((asset) => (
            <div
              key={asset.id}
              className="flex items-center justify-between rounded-xl bg-slate-50 p-2.5 border"
            >
              <div className="flex items-center gap-3">
                <img
                  src={asset.dataUrl}
                  alt={asset.name}
                  className="w-12 h-12 rounded-xl object-cover"
                />
                <div>
                  <div className="font-bold text-sm">{asset.name}</div>
                  <div className="text-xs text-slate-500">
                    {asset.kind === 'mascot' ? '主役キャラ' : 'シール'} ・ 端末内保存
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-2">
                {asset.kind === 'mascot' && (
                  <button
                    type="button"
                    onClick={async () => {
                      const updated = await setActiveLocalMascot(asset.active ? null : asset.id);
                      onLocalAssetsChange(updated);
                    }}
                    className={`px-3 py-1 rounded-lg text-xs font-bold cursor-pointer ${
                      asset.active ? 'bg-indigo-600 text-white' : 'bg-white border text-slate-700'
                    }`}
                  >
                    {asset.active ? '使用中' : '使う'}
                  </button>
                )}
                <button
                  type="button"
                  onClick={async () => {
                    const updated = await deleteLocalCustomAsset(asset.id);
                    onLocalAssetsChange(updated);
                  }}
                  className="text-xs font-bold text-rose-600 cursor-pointer"
                >
                  削除
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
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
  onLocalAssetsChange,
  onSwitchChild,
  onCreateChild,
  onTicketsSaved,
  onExit,
}: ParentDashboardProps) {
  const [tab, setTab] = useState<'analytics' | 'handwriting' | 'line' | 'settings'>('analytics');
  const [analytics, setAnalytics] = useState<ParentAnalyticsResponse | null>(null);
  const [lineData, setLineData] = useState<LineReportPreviewResponse | null>(null);
  const [tickets, setTickets] = useState<RealRewardTicket[]>(initialTickets);
  const [newTicketTitle, setNewTicketTitle] = useState('');
  const [newTicketCrowns, setNewTicketCrowns] = useState(5);
  const [assetName, setAssetName] = useState('');
  const [assetKind, setAssetKind] = useState<'mascot' | 'sticker'>('mascot');
  const [statusMsg, setStatusMsg] = useState('');
  const [errorMsg, setErrorMsg] = useState('');
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    setTickets(initialTickets);
  }, [initialTickets]);

  useEffect(() => {
    let active = true;
    setLoading(true);
    setAnalytics(null);
    setLineData(null);
    setErrorMsg('');
    void activeChildId;
    Promise.all([apiClient.getParentAnalytics(), apiClient.getLineReportPreview()])
      .then(([a, l]) => {
        if (!active) return;
        setAnalytics(a);
        setLineData(l);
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

  const handleSendTestLine = async () => {
    setStatusMsg('');
    setErrorMsg('');
    try {
      await apiClient.sendTestLineReport();
      const updated = await apiClient.getLineReportPreview();
      setLineData(updated);
      setStatusMsg('LINEレポートのテスト送信（未設定時はプレビュー保存）を完了しました。');
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : '送信に失敗しました');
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
      const dataUrl = await readFileAsDataURL(file);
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
            🔒 ロックして子ども画面へもどる
          </button>
        </div>

        <div className="max-w-6xl mx-auto px-4 pb-2 flex gap-2 overflow-x-auto">
          {(
            [
              ['analytics', '📊 3層分析＆ボトルネック'],
              ['handwriting', '✍️ 手書きギャラリー'],
              ['line', '💬 家族LINEレポート'],
              ['settings', '⚙️ ご褒美＆端末内カスタムキャラ'],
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
          onSwitchChild={handleSwitchChild}
          onCreateChild={handleCreateChild}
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
          <AnalyticsTab analytics={analytics} reward={reward} />
        )}

        {!loading && analytics && tab === 'handwriting' && <HandwritingTab analytics={analytics} />}

        {!loading && lineData && tab === 'line' && (
          <LineReportTab lineData={lineData} onSendTestLine={handleSendTestLine} />
        )}

        {!loading && tab === 'settings' && (
          <SettingsTab
            tickets={tickets}
            newTicketTitle={newTicketTitle}
            newTicketCrowns={newTicketCrowns}
            assetKind={assetKind}
            assetName={assetName}
            localAssets={localAssets}
            onNewTicketTitleChange={setNewTicketTitle}
            onNewTicketCrownsChange={setNewTicketCrowns}
            onAddTicket={handleAddTicket}
            onRemoveTicket={handleRemoveTicket}
            onAssetKindChange={setAssetKind}
            onAssetNameChange={setAssetName}
            onUploadLocalAsset={handleUploadLocalAsset}
            onLocalAssetsChange={onLocalAssetsChange}
          />
        )}
      </main>
    </div>
  );
}
