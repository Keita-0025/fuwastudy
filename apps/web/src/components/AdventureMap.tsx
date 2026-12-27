import { motion } from 'framer-motion';
import { useState } from 'react';
import {
  canStartStageSession,
  computeUnitProgressPct,
  getStageStatusMeta,
  pickDefaultAdventureUnitId,
  sortAdventureUnits,
  summarizeSubjectAdventure,
} from '../domain/adventureMap';
import { computeSubjectProgress, getSubjectLayerBadge } from '../domain/rewardsAndHome';
import { playSparkleChime } from '../lib/audio';
import type { SessionMode, SkillNode, StageStatus, SubjectPlugin, UnitBlock } from '../types/api';

interface AdventureMapProps {
  subjects: SubjectPlugin[];
  units: UnitBlock[];
  skills: SkillNode[];
  introGearActive: boolean;
  onStartSubject: (subjectId: string, mode: SessionMode, unitId?: string) => void;
}

function getStageBadgeClass(status: StageStatus): string {
  switch (status) {
    case 'locked':
      return 'bg-slate-200 text-slate-500';
    case 'active':
      return 'bg-sky-100 text-sky-800';
    case 'boss_ready':
      return 'bg-amber-200 text-amber-900';
    case 'cleared':
      return 'bg-emerald-100 text-emerald-800';
    case 'mastered':
      return 'bg-purple-100 text-purple-800';
  }
}

function getStageNodeBorder(status: StageStatus): string {
  switch (status) {
    case 'locked':
      return 'border-slate-200 bg-slate-50/80 opacity-80';
    case 'boss_ready':
      return 'border-amber-400 bg-gradient-to-br from-amber-50/95 via-white to-orange-50/90 shadow-lg';
    case 'cleared':
      return 'border-emerald-300 bg-gradient-to-br from-emerald-50/90 to-white shadow';
    case 'mastered':
      return 'border-purple-300 bg-gradient-to-br from-purple-50/90 via-white to-pink-50/90 shadow';
    case 'active':
      return 'border-sky-300 bg-white/95 shadow-md';
  }
}

function StageNodeCard({
  subject,
  unit,
  isLast,
  onStartSubject,
}: {
  subject: SubjectPlugin;
  unit: UnitBlock;
  isLast: boolean;
  onStartSubject: (subjectId: string, mode: SessionMode, unitId?: string) => void;
}) {
  const meta = getStageStatusMeta(unit.stage_status);
  const playable = canStartStageSession(unit);
  const pct = computeUnitProgressPct(unit.cleared_count, unit.total_count);

  return (
    <div className="relative flex gap-3 sm:gap-4">
      <div className="flex flex-col items-center shrink-0">
        <div
          style={playable ? { backgroundColor: `${subject.color}28` } : undefined}
          className={`w-12 h-12 rounded-2xl border-2 flex items-center justify-center text-2xl font-black shadow-sm ${
            playable
              ? 'border-white text-slate-800'
              : 'border-slate-200 bg-slate-100 text-slate-400'
          }`}
        >
          {meta.icon}
        </div>
        {!isLast && (
          <div
            className={`w-1.5 flex-1 min-h-6 my-1 rounded-full ${
              unit.boss_cleared ? 'bg-gradient-to-b from-amber-400 to-emerald-400' : 'bg-slate-200'
            }`}
          />
        )}
      </div>

      <div
        className={`flex-1 rounded-3xl border-2 p-4 mb-3 transition-all ${getStageNodeBorder(unit.stage_status)}`}
      >
        <div className="flex flex-wrap items-center justify-between gap-2 mb-1.5">
          <div className="flex items-center gap-2">
            <span className="text-xs font-black px-2.5 py-0.5 rounded-full bg-slate-800 text-white">
              ステージ {unit.order}
            </span>
            <h4 className="text-base sm:text-lg font-black text-slate-800">{unit.title}</h4>
          </div>
          <span
            className={`px-2.5 py-0.5 rounded-full text-xs font-black ${getStageBadgeClass(unit.stage_status)}`}
          >
            {meta.badge}
          </span>
        </div>

        <p className="text-xs font-bold text-slate-600 mb-2.5">{meta.hint}</p>

        <div className="flex items-center gap-3 mb-3">
          <div className="flex-1 h-2.5 rounded-full bg-slate-100 overflow-hidden">
            <div
              style={{ width: `${pct}%` }}
              className="h-full rounded-full bg-gradient-to-r from-sky-400 via-pink-400 to-amber-400 transition-all duration-300"
            />
          </div>
          <span className="text-xs font-black text-slate-600 shrink-0">
            🌱 {unit.cleared_count}/{unit.total_count} ・ 🏆 {unit.mastered_count}
          </span>
        </div>

        {playable ? (
          <div className="flex flex-wrap gap-2">
            <button
              type="button"
              onClick={() => {
                playSparkleChime('tap');
                onStartSubject(subject.id, 'practice', unit.id);
              }}
              className="fuwa-btn flex-1 min-w-32 py-2.5 px-4 rounded-2xl bg-gradient-to-r from-sky-400 to-indigo-500 text-white font-black text-sm shadow cursor-pointer"
            >
              ▶ れんしゅう
            </button>
            <button
              type="button"
              onClick={() => {
                playSparkleChime('tap');
                onStartSubject(subject.id, 'crown_test', unit.id);
              }}
              className={`fuwa-btn flex-1 min-w-32 py-2.5 px-4 rounded-2xl bg-gradient-to-r from-amber-400 to-orange-500 text-white font-black text-sm shadow cursor-pointer ${
                meta.highlightBoss ? 'ring-4 ring-amber-300/70' : ''
              }`}
            >
              👑 ボスせん
            </button>
          </div>
        ) : (
          <button
            type="button"
            disabled
            aria-disabled="true"
            className="w-full py-2.5 px-4 rounded-2xl bg-slate-200 text-slate-500 font-black text-xs sm:text-sm cursor-not-allowed"
          >
            🔒 まえの ステージの 👑ボスせん を クリアして ひらこう！
          </button>
        )}
      </div>
    </div>
  );
}

export function AdventureMap({
  subjects,
  units,
  skills,
  introGearActive,
  onStartSubject,
}: AdventureMapProps) {
  const [expandedSubjectId, setExpandedSubjectId] = useState<string>(subjects[0]?.id ?? '');

  const activeSubject = subjects.find((s) => s.id === expandedSubjectId) ?? subjects[0] ?? null;
  const activeUnits = activeSubject
    ? sortAdventureUnits(units.filter((u) => u.subject_id === activeSubject.id))
    : [];
  const defaultUnitId = pickDefaultAdventureUnitId(activeUnits);

  return (
    <section className="flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2 px-1">
        <div>
          <h2 className="text-lg sm:text-xl font-black text-slate-800">
            🗺️ きょうの ぼうけんマップ
          </h2>
          <p className="text-xs font-bold text-slate-500">
            きょうかを えらんで、🌱れんしゅう → 👑ボスせん で つぎの ステージを ひらこう！
          </p>
        </div>
        {introGearActive && (
          <span className="px-3 py-1 rounded-full bg-emerald-100 text-emerald-800 text-xs font-extrabold">
            🌱 はじめてギア ON
          </span>
        )}
      </div>

      <div className="grid grid-cols-2 sm:grid-cols-3 gap-3">
        {subjects.map((sub) => {
          const subUnits = sortAdventureUnits(units.filter((u) => u.subject_id === sub.id));
          const summary = summarizeSubjectAdventure(subUnits);
          const progress = computeSubjectProgress(skills, sub.id);
          const isSelected = activeSubject?.id === sub.id;

          return (
            <button
              key={sub.id}
              type="button"
              aria-pressed={isSelected}
              onClick={() => {
                playSparkleChime('tap');
                setExpandedSubjectId(sub.id);
              }}
              className={`fuwa-glass rounded-3xl p-3.5 text-left transition-all cursor-pointer flex flex-col gap-2 border-2 ${
                isSelected
                  ? 'border-pink-400 ring-4 ring-pink-200/70 shadow-lg scale-[1.01]'
                  : 'border-white/80 hover:border-pink-200'
              }`}
            >
              <div className="flex items-center justify-between gap-1.5">
                <span
                  style={{ backgroundColor: `${sub.color}28` }}
                  className="w-11 h-11 rounded-2xl flex items-center justify-center text-2xl shrink-0"
                >
                  {sub.icon}
                </span>
                <span className="px-2 py-0.5 rounded-full bg-slate-100 text-slate-600 text-[10px] font-bold">
                  {getSubjectLayerBadge(sub.layer_default)}
                </span>
              </div>
              <div>
                <div className="text-base font-black text-slate-800 flex items-center justify-between">
                  <span>{sub.name}</span>
                  <span className="text-xs text-pink-600">{isSelected ? '▼' : '▶'}</span>
                </div>
                <div className="text-[11px] font-bold text-slate-500 mt-0.5">
                  👑 ステージ {summary.bossClearedStages}/{summary.totalStages} ・ 🌱{' '}
                  {progress.cleared}/{progress.total}
                </div>
              </div>
            </button>
          );
        })}
      </div>

      {activeSubject && (
        <motion.div
          key={activeSubject.id}
          initial={{ opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          className="fuwa-glass rounded-[2rem] p-4 sm:p-5 border-2 border-white shadow-xl"
        >
          <div className="flex flex-wrap items-center justify-between gap-2 mb-4 pb-3 border-b border-slate-200/70">
            <div className="flex items-center gap-2.5">
              <span
                style={{ backgroundColor: `${activeSubject.color}28` }}
                className="w-11 h-11 rounded-2xl flex items-center justify-center text-2xl"
              >
                {activeSubject.icon}
              </span>
              <div>
                <h3 className="text-lg font-black text-slate-800">
                  {activeSubject.name} の ぼうけんロード
                </h3>
                <p className="text-xs font-bold text-slate-500">
                  ボスせんは まいかい あたらしい もんだいが でるよ！
                </p>
              </div>
            </div>

            {defaultUnitId && (
              <button
                type="button"
                onClick={() => {
                  playSparkleChime('tap');
                  onStartSubject(activeSubject.id, 'practice', defaultUnitId);
                }}
                className="fuwa-btn px-4 py-2 rounded-full bg-gradient-to-r from-pink-500 to-purple-500 text-white text-xs font-black shadow cursor-pointer"
              >
                ✨ おすすめから すぐ スタート
              </button>
            )}
          </div>

          <div className="flex flex-col">
            {activeUnits.map((unit, idx) => (
              <StageNodeCard
                key={unit.id}
                subject={activeSubject}
                unit={unit}
                isLast={idx === activeUnits.length - 1}
                onStartSubject={onStartSubject}
              />
            ))}
          </div>
        </motion.div>
      )}
    </section>
  );
}
