import { motion } from 'framer-motion';
import { useCallback, useEffect, useRef, useState } from 'react';
import {
  type AudioPreferences,
  JAPANESE_VOICES,
  type JapaneseVoiceId,
  VOICEVOX_CREDIT,
} from '../domain/audioVoice';
import {
  computeDaysUntilWeeklyBonus,
  computeLearningMilestoneSummary,
  computeNextTotalLoginMilestone,
  computeParentHoldProgress,
  computeTicketProgressPct,
  countUnreadLetters,
  getHomeMascotSpeech,
} from '../domain/rewardsAndHome';
import { playSparkleChime, speakVoicePreview, stopSpeaking } from '../lib/audio';
import {
  loadAudioPreferences,
  subscribeAudioPreferences,
  updateAudioPreferences,
} from '../lib/audioPreferences';
import { THEME_LIST, THEME_PALETTES } from '../lib/themes';
import type {
  CurriculumTree,
  LoginBonusResponse,
  MilestoneAward,
  RealRewardTicket,
  RewardState,
  SessionMode,
  ThemeId,
} from '../types/api';
import { AdventureMap } from './AdventureMap';
import { HomeCelebrationBanner } from './HomeCelebrationBanner';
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
  audioPrefs?: AudioPreferences;
  onSelectVoice?: (voice: JapaneseVoiceId) => void;
  onToggleBgm?: () => void;
  onSelectTheme: (theme: ThemeId) => void;
  onClaimLoginBonus: () => void;
  onStartSubject: (subjectId: string, mode: SessionMode, unitId?: string) => void;
  onOpenTab: (tab: 'gacha' | 'letters') => void;
  onRequestParentGate: () => void;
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

function HomeAudioBar({
  prefs,
  onSelectVoice,
  onToggleBgm,
}: {
  prefs: AudioPreferences;
  onSelectVoice: (voice: JapaneseVoiceId) => void;
  onToggleBgm: () => void;
}) {
  return (
    <div className="rounded-2xl bg-white/80 border border-white px-3.5 py-2.5 mb-3 flex flex-wrap items-center justify-between gap-2 shadow-sm">
      <div className="flex flex-wrap items-center gap-1.5">
        <span className="text-xs font-black text-slate-700 mr-1">🎤 こえ</span>
        {JAPANESE_VOICES.map((voice) => {
          const active = prefs.jaVoice === voice.id;
          return (
            <button
              key={voice.id}
              type="button"
              aria-pressed={active}
              onClick={() => {
                playSparkleChime('tap');
                onSelectVoice(voice.id);
              }}
              className={`fuwa-btn px-2.5 py-1 rounded-full text-xs font-extrabold border transition cursor-pointer ${
                active
                  ? 'bg-pink-500 text-white border-pink-500 shadow-sm'
                  : 'bg-white text-slate-700 border-pink-100 hover:border-pink-300'
              }`}
            >
              {voice.emoji} {voice.label}
            </button>
          );
        })}
      </div>

      <div className="flex items-center gap-1.5">
        <button
          type="button"
          onClick={() => void speakVoicePreview(prefs.jaVoice)}
          className="fuwa-btn px-3 py-1 rounded-full text-xs font-black bg-sky-500 text-white shadow-sm cursor-pointer"
        >
          🔊 ためしぎき
        </button>
        <button
          type="button"
          aria-pressed={prefs.bgmEnabled}
          onClick={() => {
            playSparkleChime('tap');
            onToggleBgm();
          }}
          className={`fuwa-btn px-3 py-1 rounded-full text-xs font-black border cursor-pointer ${
            prefs.bgmEnabled
              ? 'bg-violet-500 text-white border-violet-500 shadow-sm'
              : 'bg-slate-100 text-slate-600 border-slate-200'
          }`}
        >
          {prefs.bgmEnabled ? '🎵 BGM ON' : '🔇 BGM OFF'}
        </button>
      </div>
    </div>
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
  audioPrefs,
  onSelectVoice,
  onToggleBgm,
  onSelectTheme,
  onClaimLoginBonus,
  onStartSubject,
  onOpenTab,
  onRequestParentGate,
}: HomeRoomProps) {
  const palette = THEME_PALETTES[reward.theme_id];
  const [holdPct, setHoldPct] = useState(0);
  const [localAudioPrefs, setLocalAudioPrefs] = useState<AudioPreferences>(() =>
    loadAudioPreferences(),
  );
  const holdTimerRef = useRef<number | null>(null);
  const holdStartRef = useRef<number>(0);

  const effectiveAudioPrefs = audioPrefs ?? localAudioPrefs;
  const handleSelectVoice = (voice: JapaneseVoiceId) => {
    if (onSelectVoice) {
      onSelectVoice(voice);
      return;
    }
    setLocalAudioPrefs(updateAudioPreferences({ jaVoice: voice }));
  };
  const handleToggleBgm = () => {
    if (onToggleBgm) {
      onToggleBgm();
      return;
    }
    setLocalAudioPrefs(updateAudioPreferences({ bgmEnabled: !effectiveAudioPrefs.bgmEnabled }));
  };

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

  useEffect(() => {
    const unsub = subscribeAudioPreferences(setLocalAudioPrefs);
    return () => {
      unsub();
      stopParentHold();
      stopSpeaking();
    };
  }, [stopParentHold]);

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
        <HomeCelebrationBanner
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

          <HomeAudioBar
            prefs={effectiveAudioPrefs}
            onSelectVoice={handleSelectVoice}
            onToggleBgm={handleToggleBgm}
          />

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

        <AdventureMap
          subjects={enabledSubjects}
          units={tree.units}
          skills={tree.skills}
          introGearActive={tree.intro_gear_active}
          onStartSubject={onStartSubject}
        />

        <RealTicketsSection tickets={reward.real_tickets} />
      </main>

      <footer className="max-w-4xl mx-auto px-4 mt-6 text-center text-[11px] font-semibold text-slate-500/80">
        {VOICEVOX_CREDIT}
      </footer>
    </div>
  );
}
