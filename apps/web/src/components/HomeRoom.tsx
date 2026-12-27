import { motion } from 'framer-motion';
import { useCallback, useEffect, useRef, useState } from 'react';
import {
  computeDaysUntilWeeklyBonus,
  computeLearningMilestoneSummary,
  computeNextTotalLoginMilestone,
  computeParentHoldProgress,
  computeSubjectProgress,
  computeTicketProgressPct,
  countUnreadLetters,
  formatWelcomeBackMessage,
  getHomeMascotSpeech,
  getSubjectLayerBadge,
} from '../domain/rewardsAndHome';
import { playSparkleChime } from '../lib/audio';
import { THEME_LIST, THEME_PALETTES } from '../lib/themes';
import type {
  CurriculumTree,
  LoginBonusResponse,
  MilestoneAward,
  RealRewardTicket,
  RewardState,
  SessionMode,
  SubjectPlugin,
  ThemeId,
  UnitBlock,
} from '../types/api';
import { MascotStage } from './MascotStage';

interface HomeRoomProps {
  childName: string;
  reward: RewardState;
  tree: CurriculumTree;
  loginBonusBanner?: LoginBonusResponse | null;
  recentLearningMilestones?: MilestoneAward[];
  onDismissBanner?: () => void;
  customMascotUrl?: string | null;
  customMascotName?: string | null;
  onSelectTheme: (theme: ThemeId) => void;
  onClaimLoginBonus: () => void;
  onStartSubject: (subjectId: string, mode: SessionMode, unitId?: string) => void;
  onOpenTab: (tab: 'gacha' | 'letters') => void;
  onRequestParentGate: () => void;
}

function RewardCelebrationBanner({
  loginBonusBanner,
  recentLearningMilestones,
  onDismiss,
}: {
  loginBonusBanner?: LoginBonusResponse | null;
  recentLearningMilestones: MilestoneAward[];
  onDismiss?: () => void;
}) {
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

function SubjectCard({
  subject,
  units,
  progress,
  chosenUnitId,
  onSelectUnit,
  onStartSubject,
}: {
  subject: SubjectPlugin;
  units: UnitBlock[];
  progress: { total: number; cleared: number; mastered: number };
  chosenUnitId?: string;
  onSelectUnit: (unitId: string) => void;
  onStartSubject: (subjectId: string, mode: SessionMode, unitId?: string) => void;
}) {
  return (
    <div className="fuwa-glass rounded-3xl p-4 flex flex-col justify-between gap-3">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2.5">
          <span
            style={{ backgroundColor: `${subject.color}28` }}
            className="w-12 h-12 rounded-2xl flex items-center justify-center text-3xl"
          >
            {subject.icon}
          </span>
          <div>
            <div className="text-lg font-black text-slate-800">{subject.name}</div>
            <div className="text-xs font-bold text-slate-500">
              🌱 {progress.cleared}/{progress.total} ・ 👑 {progress.mastered}
            </div>
          </div>
        </div>
        <span className="px-2.5 py-0.5 rounded-full bg-slate-100 text-slate-600 text-[11px] font-bold">
          {getSubjectLayerBadge(subject.layer_default)}
        </span>
      </div>

      {units.length > 1 && (
        <select
          aria-label={`${subject.name}のたんげんをえらぶ`}
          value={chosenUnitId}
          onChange={(e) => onSelectUnit(e.target.value)}
          className="w-full px-3 py-1.5 rounded-xl bg-white/90 border border-slate-200 text-xs font-bold text-slate-700"
        >
          {units.map((u) => (
            <option key={u.id} value={u.id}>
              {u.title}
            </option>
          ))}
        </select>
      )}

      <div className="flex gap-2">
        <button
          type="button"
          onClick={() => onStartSubject(subject.id, 'practice')}
          className="fuwa-btn flex-1 py-2.5 rounded-2xl bg-gradient-to-r from-sky-400 to-indigo-500 text-white font-black text-sm shadow cursor-pointer"
        >
          ▶ れんしゅう
        </button>
        <button
          type="button"
          onClick={() => onStartSubject(subject.id, 'crown_test', chosenUnitId)}
          className="fuwa-btn flex-1 py-2.5 rounded-2xl bg-gradient-to-r from-amber-400 to-orange-500 text-white font-black text-sm shadow cursor-pointer"
        >
          👑 テスト
        </button>
      </div>
    </div>
  );
}

function RealTicketsSection({ tickets }: { tickets: RealRewardTicket[] }) {
  if (tickets.length === 0) return null;
  return (
    <section className="fuwa-glass rounded-3xl p-4 flex flex-col gap-2">
      <h3 className="font-black text-slate-800 text-sm">🎟️ パパ・ママの ごほうび チケット</h3>
      <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
        {tickets.map((t) => {
          const pct = computeTicketProgressPct(t.current_crowns, t.required_crowns);
          return (
            <div key={t.id} className="rounded-2xl bg-white/90 p-3 border border-pink-100">
              <div className="flex justify-between text-sm font-extrabold text-slate-800 mb-1.5">
                <span>{t.title}</span>
                <span className="text-amber-600">
                  👑 {t.current_crowns} / {t.required_crowns}
                </span>
              </div>
              <div className="h-2.5 rounded-full bg-slate-100 overflow-hidden">
                <div
                  style={{ width: `${pct}%` }}
                  className="h-full bg-gradient-to-r from-amber-400 to-pink-400"
                />
              </div>
            </div>
          );
        })}
      </div>
    </section>
  );
}

export function HomeRoom({
  childName,
  reward,
  tree,
  loginBonusBanner,
  recentLearningMilestones = [],
  onDismissBanner,
  customMascotUrl,
  customMascotName,
  onSelectTheme,
  onClaimLoginBonus,
  onStartSubject,
  onOpenTab,
  onRequestParentGate,
}: HomeRoomProps) {
  const palette = THEME_PALETTES[reward.theme_id];
  const [holdPct, setHoldPct] = useState(0);
  const [selectedUnits, setSelectedUnits] = useState<Record<string, string>>({});
  const holdTimerRef = useRef<number | null>(null);
  const holdStartRef = useRef<number>(0);

  const enabledSubjects = tree.subjects.filter((s) => s.enabled);
  const unreadLetters = countUnreadLetters(reward.letters);
  const nextTotalMilestone = computeNextTotalLoginMilestone(reward.total_login_days);
  const weeklyCountdown = computeDaysUntilWeeklyBonus(reward.login_streak);
  const learningSummary = computeLearningMilestoneSummary(reward.learning_milestones ?? []);
  const firstRevengeSkill = tree.skills.find((s) => s.mastery_state === 'revenge_needed');
  const firstDueMasterySkill = tree.skills.find((s) => s.due_for_delayed_mastery);
  const roomFurnitureItems = reward.room_furniture
    .map((id) => reward.catalog.find((c) => c.id === id))
    .filter((x): x is NonNullable<typeof x> => Boolean(x));

  const stopParentHold = useCallback(() => {
    if (holdTimerRef.current) {
      window.clearInterval(holdTimerRef.current);
      holdTimerRef.current = null;
    }
    setHoldPct(0);
  }, []);

  const startParentHold = () => {
    holdStartRef.current = Date.now();
    if (holdTimerRef.current) window.clearInterval(holdTimerRef.current);
    holdTimerRef.current = window.setInterval(() => {
      const progress = computeParentHoldProgress(Date.now() - holdStartRef.current);
      setHoldPct(progress.pct);
      if (progress.completed) {
        stopParentHold();
        onRequestParentGate();
      }
    }, 50);
  };

  useEffect(() => () => stopParentHold(), [stopParentHold]);

  return (
    <div className={`fuwa-kid-noselect min-h-screen bg-gradient-to-br ${palette.bgGradient} pb-28`}>
      <header className="max-w-4xl mx-auto px-4 pt-4 flex flex-wrap items-center justify-between gap-2">
        <div className="flex flex-wrap items-center gap-2">
          <div className="fuwa-glass rounded-full px-4 py-2 flex items-center gap-2 font-black text-slate-800">
            <span className="text-xl">💎</span>
            <span>{reward.stones}</span>
          </div>
          <div className="fuwa-glass rounded-full px-3.5 py-2 flex items-center gap-1.5 font-extrabold text-amber-700 text-sm">
            <span>🎫</span>
            <span>{reward.gacha_tickets}</span>
          </div>
          <div className="fuwa-glass rounded-full px-3.5 py-2 hidden sm:flex items-center gap-1.5 font-extrabold text-purple-700 text-sm">
            <span>✨</span>
            <span>{reward.login_streak}にち れんぞく</span>
          </div>
          <div className="fuwa-glass rounded-full px-3.5 py-2 hidden md:flex items-center gap-1.5 font-extrabold text-sky-700 text-sm">
            <span>📅</span>
            <span>るいけい {reward.total_login_days}にち</span>
          </div>
        </div>

        <button
          type="button"
          onPointerDown={(e) => {
            e.currentTarget.setPointerCapture(e.pointerId);
            startParentHold();
          }}
          onPointerUp={stopParentHold}
          onPointerLeave={stopParentHold}
          onPointerCancel={stopParentHold}
          onKeyDown={(e) => {
            if ((e.key === 'Enter' || e.key === ' ') && !e.repeat) startParentHold();
          }}
          onKeyUp={stopParentHold}
          onContextMenu={(e) => e.preventDefault()}
          title="3びょう ながおしで パパ・ママがめん"
          className="relative overflow-hidden fuwa-glass rounded-full px-4 py-2 text-xs font-extrabold text-slate-600 cursor-pointer"
        >
          <span
            style={{ width: `${holdPct}%` }}
            className="absolute inset-y-0 left-0 bg-indigo-400/35 transition-[width] duration-75"
          />
          <span className="relative">🔒 パパ・ママ（3びょう ながおし）</span>
        </button>
      </header>

      <main className="max-w-4xl mx-auto px-4 mt-4 flex flex-col gap-5">
        <RewardCelebrationBanner
          loginBonusBanner={loginBonusBanner}
          recentLearningMilestones={recentLearningMilestones}
          onDismiss={onDismissBanner}
        />

        <section
          className={`relative rounded-[2rem] p-6 bg-gradient-to-b ${palette.roomWall} border-4 border-white shadow-2xl overflow-hidden`}
        >
          <div className="flex flex-wrap items-center justify-between gap-2 mb-3">
            <div className="text-lg sm:text-xl font-black text-slate-800">
              🏠 {childName}の ふわスタおへや
            </div>
            <div className="flex items-center gap-1.5">
              {THEME_LIST.map((t) => (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => {
                    playSparkleChime('tap');
                    onSelectTheme(t.id);
                  }}
                  className={`fuwa-btn px-3 py-1.5 rounded-full text-xs font-black border-2 cursor-pointer ${
                    reward.theme_id === t.id
                      ? 'bg-slate-800 text-white border-slate-800 shadow'
                      : 'bg-white/90 text-slate-700 border-white'
                  }`}
                >
                  {t.name}
                </button>
              ))}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2 mb-3 text-xs font-extrabold">
            <span className="px-3 py-1 rounded-full bg-white/85 text-purple-700 shadow-sm">
              {reward.claimed_today && weeklyCountdown.isWeeklyMilestoneHit
                ? `🎉 ${reward.login_streak}にち しゅうかんボーナス たっせい！`
                : `🎁 しゅうかんボーナスまで あと${weeklyCountdown.remainingDays}にち`}
            </span>
            <span className="px-3 py-1 rounded-full bg-white/85 text-sky-700 shadow-sm">
              🌟 るいけい{reward.total_login_days}にち（つぎの {nextTotalMilestone.targetDays}
              にちまで あと{nextTotalMilestone.remainingDays}にち）
            </span>
            <span className="px-3 py-1 rounded-full bg-white/85 text-amber-700 shadow-sm">
              🏆 じっせき {learningSummary.claimed}/{learningSummary.total}（
              {learningSummary.completionPct}%）
            </span>
          </div>

          <div className="relative flex flex-col sm:flex-row items-center justify-around gap-4 py-2">
            <div className="flex sm:flex-col gap-3 text-4xl">
              {roomFurnitureItems.length > 0 ? (
                roomFurnitureItems.map((f) => (
                  <motion.div
                    key={f.id}
                    animate={{ y: [0, -4, 0] }}
                    transition={{ duration: 3, repeat: Infinity }}
                    title={f.name}
                    className="w-14 h-14 rounded-2xl bg-white/80 shadow flex items-center justify-center"
                  >
                    {f.emoji}
                  </motion.div>
                ))
              ) : (
                <div className="w-14 h-14 rounded-2xl bg-white/70 flex items-center justify-center">
                  🧸
                </div>
              )}
            </div>

            <MascotStage
              themeId={reward.theme_id}
              customMascotUrl={customMascotUrl}
              customMascotName={customMascotName}
              equippedAccessories={reward.equipped_accessories}
              catalog={reward.catalog}
              mood="idle"
              speechBubble={getHomeMascotSpeech(reward.claimed_today, unreadLetters)}
            />

            <div className="flex flex-col gap-2.5 w-full sm:w-52">
              {!reward.claimed_today && (
                <button
                  type="button"
                  onClick={() => {
                    playSparkleChime('fanfare');
                    onClaimLoginBonus();
                  }}
                  className="fuwa-btn py-3 px-4 rounded-2xl bg-gradient-to-r from-amber-400 to-pink-500 text-white font-black text-sm shadow-lg animate-pulse cursor-pointer"
                >
                  🎁 まいにち ボーナス（💎+10）
                </button>
              )}

              {firstRevengeSkill && (
                <button
                  type="button"
                  onClick={() => onStartSubject(firstRevengeSkill.subject_id, 'revenge')}
                  className="fuwa-btn py-3 px-4 rounded-2xl bg-gradient-to-r from-orange-400 to-rose-500 text-white font-black text-sm shadow-lg cursor-pointer"
                >
                  🔥 リベンジ チャンス（💎+30）
                </button>
              )}

              {firstDueMasterySkill && (
                <button
                  type="button"
                  onClick={() =>
                    onStartSubject(firstDueMasterySkill.subject_id, 'surprise_mastery')
                  }
                  className="fuwa-btn py-3 px-4 rounded-2xl bg-gradient-to-r from-violet-500 to-fuchsia-500 text-white font-black text-sm shadow-lg cursor-pointer"
                >
                  ⭐ ぬきうち マスター（💎+50）
                </button>
              )}

              <button
                type="button"
                onClick={() => onOpenTab('gacha')}
                className="fuwa-btn py-3 px-4 rounded-2xl bg-white/95 text-pink-600 border-2 border-pink-200 font-black text-sm shadow cursor-pointer"
              >
                🎀 ガチャ・きせかえ・シールちょう
              </button>

              <button
                type="button"
                onClick={() => onOpenTab('letters')}
                className="fuwa-btn py-3 px-4 rounded-2xl bg-white/95 text-purple-700 border-2 border-purple-200 font-black text-sm shadow flex items-center justify-center gap-2 cursor-pointer"
              >
                <span>💌 ひみつの てがみ</span>
                {unreadLetters > 0 && (
                  <span className="px-2 py-0.5 rounded-full bg-rose-500 text-white text-xs">
                    {unreadLetters}
                  </span>
                )}
              </button>
            </div>
          </div>
        </section>

        <section className="flex flex-col gap-3">
          <div className="flex items-center justify-between px-1">
            <h2 className="text-lg font-black text-slate-800">🌈 きょうの ぼうけんを えらぼう！</h2>
            {tree.intro_gear_active && (
              <span className="px-3 py-1 rounded-full bg-emerald-100 text-emerald-800 text-xs font-extrabold">
                🌱 はじめてギア ON
              </span>
            )}
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
            {enabledSubjects.map((sub) => {
              const subUnits = tree.units.filter((u) => u.subject_id === sub.id);
              const chosenUnitId = selectedUnits[sub.id] || subUnits[0]?.id;
              return (
                <SubjectCard
                  key={sub.id}
                  subject={sub}
                  units={subUnits}
                  progress={computeSubjectProgress(tree.skills, sub.id)}
                  chosenUnitId={chosenUnitId}
                  onSelectUnit={(unitId) =>
                    setSelectedUnits((prev) => ({ ...prev, [sub.id]: unitId }))
                  }
                  onStartSubject={onStartSubject}
                />
              );
            })}
          </div>
        </section>

        <RealTicketsSection tickets={reward.real_tickets} />
      </main>
    </div>
  );
}
