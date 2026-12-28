import { motion } from 'framer-motion';
import { useEffect, useRef, useState } from 'react';
import { canAddMoreChildren } from '../domain/childProfiles';
import { playSparkleChime, speakQuestion, stopSpeaking } from '../lib/audio';
import { THEME_PALETTES } from '../lib/themes';
import type { ChildProfile } from '../types/api';

interface ProfileSelectorProps {
  childrenList: ChildProfile[];
  onSelectChild: (childId: string) => Promise<void>;
  onOpenParentDashboard: () => Promise<void> | void;
  onRequestAddChild: () => Promise<void> | void;
}

function getChildGridClass(count: number): string {
  if (count <= 1) {
    return 'grid grid-cols-1 max-w-[230px] sm:max-w-[260px] mx-auto w-full gap-4';
  }
  if (count === 2) {
    return 'grid grid-cols-2 max-w-xl mx-auto w-full gap-3 sm:gap-5';
  }
  return 'grid grid-cols-2 sm:grid-cols-3 max-w-3xl mx-auto w-full gap-3 sm:gap-5';
}

export function ProfileSelector({
  childrenList,
  onSelectChild,
  onOpenParentDashboard,
  onRequestAddChild,
}: ProfileSelectorProps) {
  const [pendingChildId, setPendingChildId] = useState<string | null>(null);
  const [pendingParentAction, setPendingParentAction] = useState(false);
  const [localError, setLocalError] = useState('');
  const inFlightRef = useRef(false);

  const busy = pendingChildId !== null || pendingParentAction;
  const canAddChild = canAddMoreChildren(childrenList.length);

  useEffect(() => () => stopSpeaking(), []);

  const handleSelect = async (childId: string) => {
    if (inFlightRef.current) return;
    inFlightRef.current = true;
    stopSpeaking();
    playSparkleChime('tap');
    setPendingChildId(childId);
    setLocalError('');
    try {
      await onSelectChild(childId);
    } catch (err) {
      setLocalError(
        err instanceof Error ? err.message : 'プロフィールの きりかえに しっぱいしました',
      );
    } finally {
      inFlightRef.current = false;
      setPendingChildId(null);
    }
  };

  const handleParentAction = async (action: () => Promise<void> | void) => {
    if (inFlightRef.current) return;
    inFlightRef.current = true;
    stopSpeaking();
    playSparkleChime('tap');
    setPendingParentAction(true);
    setLocalError('');
    try {
      await action();
    } catch (err) {
      setLocalError(
        err instanceof Error ? err.message : 'おとなメニューの きどうに しっぱいしました',
      );
    } finally {
      inFlightRef.current = false;
      setPendingParentAction(false);
    }
  };

  return (
    <div className="fuwa-kid-noselect min-h-screen bg-gradient-to-br from-sky-100 via-pink-50 to-purple-100 px-4 py-6 sm:py-10 flex flex-col items-center justify-center overflow-x-hidden">
      <div className="w-full max-w-3xl flex flex-col gap-6 sm:gap-8">
        <header className="text-center flex flex-col items-center gap-2">
          <span className="fuwa-glass inline-flex items-center gap-1.5 px-4 py-1.5 rounded-full text-xs sm:text-sm font-black text-purple-700">
            ✨ ふわスタ
          </span>
          <h1 className="text-3xl sm:text-4xl font-black text-slate-800 tracking-tight">
            だれが つかう？
          </h1>
          <p className="text-sm sm:text-base font-extrabold text-slate-600">
            じぶんの キャラを タップしてね（🔊で なまえが きけるよ）
          </p>
        </header>

        {localError && (
          <div
            role="alert"
            className="max-w-xl mx-auto w-full rounded-2xl bg-rose-50 border-2 border-rose-200 px-4 py-3 text-sm font-bold text-rose-700 text-center"
          >
            {localError}
          </div>
        )}

        <section
          aria-label="おこさまプロフィール"
          className={getChildGridClass(childrenList.length)}
        >
          {childrenList.map((child) => {
            const palette = THEME_PALETTES[child.theme_id] ?? THEME_PALETTES.sky;
            const isPending = pendingChildId === child.id;
            return (
              <div key={child.id} className="relative min-w-0">
                <motion.button
                  type="button"
                  disabled={busy}
                  whileTap={busy ? undefined : { scale: 0.96 }}
                  onClick={() => void handleSelect(child.id)}
                  className="fuwa-glass fuwa-btn w-full rounded-[1.75rem] p-4 sm:p-6 flex flex-col items-center gap-2.5 sm:gap-3 text-center cursor-pointer min-w-0 disabled:opacity-65 disabled:cursor-wait"
                >
                  <div
                    className={`w-20 h-20 sm:w-24 sm:h-24 rounded-full p-1 bg-white shadow-lg ring-4 ${palette.ring} shrink-0`}
                  >
                    <img
                      src={palette.mascotImage}
                      alt={`${child.name}（${palette.mascotName}）`}
                      className="w-full h-full object-cover rounded-full"
                    />
                  </div>
                  <span className="text-lg sm:text-xl font-black text-slate-800 max-w-full truncate">
                    {child.name}
                  </span>
                  <span
                    className={`px-3 py-0.5 rounded-full text-xs font-extrabold shadow-sm ${palette.badgeBg}`}
                  >
                    {palette.name}
                  </span>
                  {isPending && (
                    <span className="text-xs font-extrabold text-purple-600">じゅんびちゅう…</span>
                  )}
                </motion.button>
                <button
                  type="button"
                  disabled={busy}
                  aria-label={`${child.name}の なまえを きく`}
                  title={`${child.name}の なまえを きく`}
                  onClick={() => {
                    void speakQuestion({
                      text: `${child.name}の おへや`,
                      lang: 'ja-JP',
                    });
                  }}
                  className="fuwa-btn absolute top-2.5 right-2.5 w-8 h-8 sm:w-9 sm:h-9 rounded-full bg-white/95 border border-slate-200 shadow-sm flex items-center justify-center text-sm sm:text-base cursor-pointer disabled:opacity-50"
                >
                  🔊
                </button>
              </div>
            );
          })}
        </section>

        <section aria-label="おとな・せっていメニュー" className="flex flex-col gap-3 pt-1">
          <div className="max-w-xl mx-auto w-full flex items-center gap-3">
            <div className="h-px flex-1 bg-slate-300/70" />
            <span className="text-xs font-extrabold text-slate-500 tracking-wider">
              おとなの メニュー
            </span>
            <div className="h-px flex-1 bg-slate-300/70" />
          </div>

          <div className="max-w-xl mx-auto w-full flex flex-col gap-3">
            <button
              type="button"
              disabled={busy}
              onClick={() => void handleParentAction(onOpenParentDashboard)}
              className="fuwa-btn w-full rounded-2xl bg-gradient-to-r from-indigo-900 via-indigo-800 to-slate-800 text-white px-4 sm:px-5 py-3.5 sm:py-4 shadow-lg border border-indigo-400/30 flex items-center justify-between gap-2 sm:gap-3 cursor-pointer disabled:opacity-60"
            >
              <div className="flex items-center gap-2.5 sm:gap-3 text-left min-w-0">
                <span
                  aria-hidden="true"
                  className="w-9 h-9 sm:w-10 sm:h-10 rounded-xl bg-white/15 flex items-center justify-center text-lg sm:text-xl shrink-0"
                >
                  🔒
                </span>
                <div className="min-w-0">
                  <div className="font-black text-sm sm:text-lg leading-snug">
                    <span className="whitespace-nowrap">パパ・ママ</span>
                    <span className="whitespace-nowrap text-xs sm:text-base font-extrabold text-indigo-100">
                      （かんりがめん）
                    </span>
                  </div>
                  <div className="text-[11px] sm:text-xs font-bold text-indigo-200 mt-0.5">
                    3そうぶんせき・LINE・せってい
                  </div>
                </div>
              </div>
              <span className="shrink-0 px-2.5 sm:px-3 py-1 rounded-full bg-indigo-500/40 border border-indigo-300/40 text-[11px] sm:text-xs font-black text-indigo-100 whitespace-nowrap">
                PIN 4〜8けた
              </span>
            </button>

            {canAddChild && (
              <button
                type="button"
                disabled={busy}
                onClick={() => void handleParentAction(onRequestAddChild)}
                className="fuwa-btn w-full rounded-2xl bg-white/85 hover:bg-white text-indigo-800 border-2 border-indigo-200 px-5 py-3 font-black text-sm shadow-sm flex items-center justify-center gap-2 cursor-pointer disabled:opacity-60"
              >
                <span>＋ おこさまを ついか（🔒 親PIN）</span>
              </button>
            )}
          </div>
        </section>
      </div>
    </div>
  );
}
