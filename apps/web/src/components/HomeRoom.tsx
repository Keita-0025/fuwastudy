import { useEffect, useRef, useState } from 'react';
import { motion } from 'framer-motion';
import type { CurriculumTree, RewardState, SessionMode, ThemeId } from '../types/api';
import { THEME_LIST, THEME_PALETTES } from '../lib/themes';
import { MascotStage } from './MascotStage';
import { playSparkleChime } from '../lib/audio';

interface HomeRoomProps {
  childName: string;
  reward: RewardState;
  tree: CurriculumTree;
  customMascotUrl?: string | null;
  customMascotName?: string | null;
  onSelectTheme: (theme: ThemeId) => void;
  onClaimLoginBonus: () => void;
  onStartSubject: (subjectId: string, mode: SessionMode, unitId?: string) => void;
  onOpenTab: (tab: 'gacha' | 'letters') => void;
  onRequestParentGate: () => void;
}

export function HomeRoom({
  childName,
  reward,
  tree,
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
  const unreadLetters = reward.letters.filter((l) => l.unlocked && !l.read).length;
  const revengeSkills = tree.skills.filter((s) => s.mastery_state === 'revenge_needed');
  const dueMasterySkills = tree.skills.filter((s) => s.due_for_delayed_mastery);
  const roomFurnitureItems = reward.room_furniture
    .map((id) => reward.catalog.find((c) => c.id === id))
    .filter((x): x is NonNullable<typeof x> => Boolean(x));

  const startParentHold = () => {
    holdStartRef.current = Date.now();
    if (holdTimerRef.current) window.clearInterval(holdTimerRef.current);
    holdTimerRef.current = window.setInterval(() => {
      const elapsed = Date.now() - holdStartRef.current;
      const pct = Math.min(100, (elapsed / 3000) * 100);
      setHoldPct(pct);
      if (elapsed >= 3000) {
        stopParentHold();
        onRequestParentGate();
      }
    }, 50);
  };

  const stopParentHold = () => {
    if (holdTimerRef.current) {
      window.clearInterval(holdTimerRef.current);
      holdTimerRef.current = null;
    }
    setHoldPct(0);
  };

  useEffect(() => () => stopParentHold(), []);

  return (
    <div className={`fuwa-kid-noselect min-h-screen bg-gradient-to-br ${palette.bgGradient} pb-28`}>
      <header className="max-w-4xl mx-auto px-4 pt-4 flex flex-wrap items-center justify-between gap-2">
        <div className="flex items-center gap-2">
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
                <div className="w-14 h-14 rounded-2xl bg-white/70 flex items-center justify-center">🧸</div>
              )}
            </div>

            <MascotStage
              themeId={reward.theme_id}
              customMascotUrl={customMascotUrl}
              customMascotName={customMascotName}
              equippedAccessories={reward.equipped_accessories}
              catalog={reward.catalog}
              mood="idle"
              speechBubble={
                !reward.claimed_today
                  ? '🎁 きょうの ログイン ボーナスが とどいてるよ！'
                  : unreadLetters > 0
                    ? `💌 ひみつの てがみが ${unreadLetters}つう とどいてるよ！`
                    : 'きょうは どの ぼうけんに いこうかな？'
              }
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

              {revengeSkills.length > 0 && (
                <button
                  type="button"
                  onClick={() => onStartSubject(revengeSkills[0].subject_id, 'revenge')}
                  className="fuwa-btn py-3 px-4 rounded-2xl bg-gradient-to-r from-orange-400 to-rose-500 text-white font-black text-sm shadow-lg cursor-pointer"
                >
                  🔥 リベンジ チャンス（💎+30）
                </button>
              )}

              {dueMasterySkills.length > 0 && (
                <button
                  type="button"
                  onClick={() => onStartSubject(dueMasterySkills[0].subject_id, 'surprise_mastery')}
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
                  <span className="px-2 py-0.5 rounded-full bg-rose-500 text-white text-xs">{unreadLetters}</span>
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
              const subSkills = tree.skills.filter((sk) => sk.subject_id === sub.id);
              const subUnits = tree.units.filter((u) => u.subject_id === sub.id);
              const cleared = subSkills.filter((sk) => sk.practice_cleared).length;
              const mastered = subSkills.filter((sk) => sk.self_mastered).length;
              const chosenUnitId = selectedUnits[sub.id] || subUnits[0]?.id;
              const layerBadge = sub.layer_default === 1 ? '🛠️ どうぐ' : sub.layer_default === 2 ? '📖 よみとり' : '💡 かんがえる';

              return (
                <div
                  key={sub.id}
                  className="fuwa-glass rounded-3xl p-4 flex flex-col justify-between gap-3"
                >
                  <div className="flex items-center justify-between">
                    <div className="flex items-center gap-2.5">
                      <span
                        style={{ backgroundColor: `${sub.color}28` }}
                        className="w-12 h-12 rounded-2xl flex items-center justify-center text-3xl"
                      >
                        {sub.icon}
                      </span>
                      <div>
                        <div className="text-lg font-black text-slate-800">{sub.name}</div>
                        <div className="text-xs font-bold text-slate-500">
                          🌱 {cleared}/{subSkills.length} ・ 👑 {mastered}
                        </div>
                      </div>
                    </div>
                    <span className="px-2.5 py-0.5 rounded-full bg-slate-100 text-slate-600 text-[11px] font-bold">
                      {layerBadge}
                    </span>
                  </div>

                  {subUnits.length > 1 && (
                    <select
                      aria-label={`${sub.name}のたんげんをえらぶ`}
                      value={chosenUnitId}
                      onChange={(e) =>
                        setSelectedUnits((prev) => ({ ...prev, [sub.id]: e.target.value }))
                      }
                      className="w-full px-3 py-1.5 rounded-xl bg-white/90 border border-slate-200 text-xs font-bold text-slate-700"
                    >
                      {subUnits.map((u) => (
                        <option key={u.id} value={u.id}>
                          {u.title}
                        </option>
                      ))}
                    </select>
                  )}

                  <div className="flex gap-2">
                    <button
                      type="button"
                      onClick={() => onStartSubject(sub.id, 'practice')}
                      className="fuwa-btn flex-1 py-2.5 rounded-2xl bg-gradient-to-r from-sky-400 to-indigo-500 text-white font-black text-sm shadow cursor-pointer"
                    >
                      ▶ れんしゅう
                    </button>
                    <button
                      type="button"
                      onClick={() => onStartSubject(sub.id, 'crown_test', chosenUnitId)}
                      className="fuwa-btn flex-1 py-2.5 rounded-2xl bg-gradient-to-r from-amber-400 to-orange-500 text-white font-black text-sm shadow cursor-pointer"
                    >
                      👑 テスト
                    </button>
                  </div>
                </div>
              );
            })}
          </div>
        </section>

        {reward.real_tickets.length > 0 && (
          <section className="fuwa-glass rounded-3xl p-4 flex flex-col gap-2">
            <h3 className="font-black text-slate-800 text-sm">🎟️ パパ・ママの ごほうび チケット</h3>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              {reward.real_tickets.map((t) => {
                const pct = Math.min(100, Math.round((t.current_crowns / Math.max(1, t.required_crowns)) * 100));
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
        )}
      </main>
    </div>
  );
}
