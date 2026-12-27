import {
  computeDailyPracticeStonesRemaining,
  computeDaysUntilWeeklyBonus,
  computeLearningMilestoneSummary,
  computeNextTotalLoginMilestone,
} from '../domain/rewardsAndHome';
import type { RewardState } from '../types/api';

interface ParentRewardSummaryProps {
  reward: RewardState;
}

const CATEGORY_LABELS: Record<'mastered_skills' | 'crown_tests' | 'revenge_successes', string> = {
  mastered_skills: '🌟 マスタースキル数',
  crown_tests: '👑 理解度テスト突破数',
  revenge_successes: '🔥 リベンジ成功数',
};

export function ParentRewardSummary({ reward }: ParentRewardSummaryProps) {
  const learningMilestones = reward.learning_milestones ?? [];
  const nextTotal = computeNextTotalLoginMilestone(reward.total_login_days);
  const weekly = computeDaysUntilWeeklyBonus(reward.login_streak);
  const learningSummary = computeLearningMilestoneSummary(learningMilestones);
  const practiceCap = computeDailyPracticeStonesRemaining(
    reward.daily_practice_stones_earned,
    reward.daily_practice_stones_limit,
  );

  return (
    <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-black text-slate-900">
          💎 継続＆学習マイルストーン進捗（4系統報酬エコノミー）
        </h2>
        <span className="text-xs font-bold text-slate-500">
          練習💎 今日の獲得: {practiceCap.earned} / {practiceCap.limit}
          {practiceCap.capReached ? '（上限到達・練習継続OK）' : ''}
        </span>
      </div>

      <div className="grid grid-cols-1 sm:grid-cols-3 gap-4">
        <div className="rounded-xl bg-sky-50/70 p-4 border border-sky-200">
          <div className="text-xs font-bold text-sky-800">累計ログイン日数（消えない記録）</div>
          <div className="text-2xl font-black text-sky-900 mt-1">{reward.total_login_days}日</div>
          <div className="text-xs text-sky-700 mt-1">
            次の節目（{nextTotal.targetDays}日）まであと {nextTotal.remainingDays}日
          </div>
        </div>

        <div className="rounded-xl bg-purple-50/70 p-4 border border-purple-200">
          <div className="text-xs font-bold text-purple-800">最長連続記録 / 現在の連続</div>
          <div className="text-2xl font-black text-purple-900 mt-1">
            {reward.max_login_streak}日
            <span className="text-sm font-bold text-purple-700 ml-2">
              （いま {reward.login_streak}日連続）
            </span>
          </div>
          <div className="text-xs text-purple-700 mt-1">
            次の7日週間ボーナス（{weekly.nextTargetStreak}日目）まであと {weekly.remainingDays}日
          </div>
        </div>

        <div className="rounded-xl bg-amber-50/70 p-4 border border-amber-200">
          <div className="text-xs font-bold text-amber-800">学習マイルストーン進捗</div>
          <div className="flex items-baseline justify-between mt-1">
            <span className="text-2xl font-black text-amber-900">
              {learningSummary.completionPct}%
            </span>
            <span className="text-xs font-bold text-amber-800">
              {learningSummary.claimed} / {learningSummary.total} 達成
            </span>
          </div>
          <div className="h-2 rounded-full bg-amber-200/70 overflow-hidden mt-2">
            <div
              style={{ width: `${learningSummary.completionPct}%` }}
              className="h-full bg-amber-500"
            />
          </div>
        </div>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-3 gap-3">
        {(['mastered_skills', 'crown_tests', 'revenge_successes'] as const).map((cat) => {
          const catStats = learningSummary.byCategory[cat];
          const items = learningMilestones.filter((m) => m.category === cat);
          return (
            <div key={cat} className="rounded-xl bg-slate-50 border border-slate-200 p-3.5">
              <div className="flex items-center justify-between text-xs font-black text-slate-800 mb-2">
                <span>{CATEGORY_LABELS[cat]}</span>
                <span className="text-indigo-600">
                  {catStats.claimed}/{catStats.total}（{catStats.completionPct}%）
                </span>
              </div>
              <div className="flex flex-wrap gap-1.5">
                {items.map((item) => (
                  <span
                    key={item.id}
                    className={`px-2 py-0.5 rounded-full text-[11px] font-bold ${
                      item.claimed
                        ? 'bg-emerald-100 text-emerald-800'
                        : 'bg-white text-slate-500 border border-slate-200'
                    }`}
                  >
                    {item.claimed ? '✓ ' : ''}
                    {item.target}（💎+{item.stones_reward}）
                  </span>
                ))}
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}
