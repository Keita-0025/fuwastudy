import type { ParentAnalyticsResponse, RewardState } from '../types/api';
import { ParentRewardSummary } from './ParentRewardSummary';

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

export function ParentAnalyticsTab({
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

export function ParentHandwritingTab({ analytics }: { analytics: ParentAnalyticsResponse }) {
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
