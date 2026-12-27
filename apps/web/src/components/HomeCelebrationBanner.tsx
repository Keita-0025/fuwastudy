import { motion } from 'framer-motion';
import { formatWelcomeBackMessage } from '../domain/rewardsAndHome';
import type { LoginBonusResponse, MilestoneAward } from '../types/api';

interface HomeCelebrationBannerProps {
  loginBonusBanner?: LoginBonusResponse | null;
  recentLearningMilestones: MilestoneAward[];
  onDismiss?: () => void;
}

export function HomeCelebrationBanner({
  loginBonusBanner,
  recentLearningMilestones,
  onDismiss,
}: HomeCelebrationBannerProps) {
  const hasLoginBanner = Boolean(loginBonusBanner && !loginBonusBanner.already_claimed);
  const hasLearningBanner = recentLearningMilestones.length > 0;
  if (!hasLoginBanner && !hasLearningBanner) return null;

  return (
    <motion.section
      initial={{ opacity: 0, y: -10 }}
      animate={{ opacity: 1, y: 0 }}
      className="rounded-3xl p-4 sm:p-5 bg-gradient-to-r from-amber-100 via-pink-100 to-purple-100 border-2 border-amber-300 shadow-lg flex flex-col gap-2.5"
    >
      <div className="flex items-start justify-between gap-3">
        <div className="flex flex-col gap-1.5">
          {loginBonusBanner && !loginBonusBanner.already_claimed && (
            <>
              {loginBonusBanner.welcome_back && (
                <div className="text-sm sm:text-base font-black text-rose-700">
                  🌸 {formatWelcomeBackMessage(loginBonusBanner.total_login_days)}
                </div>
              )}
              <div className="text-sm sm:text-base font-black text-amber-800">
                🎁 まいにち ボーナス ゲット！（💎+{loginBonusBanner.stones_awarded}
                {loginBonusBanner.tickets_awarded > 0
                  ? ` ・ 🎫+${loginBonusBanner.tickets_awarded}`
                  : ''}
                ）
              </div>
              {loginBonusBanner.weekly_bonus_awarded && (
                <div className="inline-flex flex-wrap items-center gap-1.5 px-3 py-1 rounded-full bg-white/90 text-purple-800 text-xs font-black shadow-sm w-fit">
                  ✨ {loginBonusBanner.login_streak}にち れんぞく しゅうかんボーナス！（💎+
                  {loginBonusBanner.weekly_bonus_stones} ＆ 🎫+1）
                </div>
              )}
              {(loginBonusBanner.login_milestones_awarded ?? []).map((m) => (
                <div
                  key={m.id}
                  className="inline-flex flex-wrap items-center gap-1.5 px-3 py-1 rounded-full bg-white/90 text-pink-700 text-xs font-black shadow-sm w-fit"
                >
                  🎉 {m.title}（💎+{m.stones_awarded}
                  {m.ticket_awarded > 0 ? ` ・ 🎫+${m.ticket_awarded}` : ''}）
                </div>
              ))}
            </>
          )}
          {recentLearningMilestones.map((m) => (
            <div
              key={m.id}
              className="inline-flex flex-wrap items-center gap-1.5 px-3 py-1 rounded-full bg-white/90 text-indigo-800 text-xs font-black shadow-sm w-fit"
            >
              🏆 がくしゅう じっせき たっせい！ {m.title}（💎+{m.stones_awarded}）
            </div>
          ))}
        </div>
        {onDismiss && (
          <button
            type="button"
            onClick={onDismiss}
            aria-label="おいわいバナーをとじる"
            className="px-3 py-1 rounded-full bg-white/90 text-slate-600 text-xs font-black shadow cursor-pointer shrink-0"
          >
            ✕
          </button>
        )}
      </div>
    </motion.section>
  );
}
