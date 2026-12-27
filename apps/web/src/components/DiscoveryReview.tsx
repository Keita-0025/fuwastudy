import { useEffect, useState } from 'react';
import { motion } from 'framer-motion';
import type { DiscoveryConfig } from '../types/api';
import { ClockFace } from './ClockFace';
import { AudioControls } from './AudioControls';
import { playSparkleChime, speakQuestion, stopSpeaking } from '../lib/audio';

interface DiscoveryReviewProps {
  config: DiscoveryConfig;
  difficultyTag?: string;
  voicePitch?: number;
  onComplete: () => void;
}

export function DiscoveryReview({ config, difficultyTag, voicePitch, onComplete }: DiscoveryReviewProps) {
  useEffect(() => {
    void speakQuestion({
      text: config.prompt,
      lang: 'ja-JP',
      pitch: voicePitch,
    });
    return () => stopSpeaking();
  }, [config.prompt, voicePitch]);

  return (
    <motion.div
      initial={{ opacity: 0, scale: 0.96 }}
      animate={{ opacity: 1, scale: 1 }}
      className="fuwa-kid-noselect fuwa-glass rounded-3xl p-5 sm:p-6 w-full max-w-xl mx-auto flex flex-col items-center gap-4 border-4 border-amber-300"
    >
      <div className="inline-flex items-center gap-2 px-4 py-1.5 rounded-full bg-amber-400 text-white font-extrabold text-sm shadow">
        <span>🔍</span>
        <span>ひみつの こうりゃく タイム！ ゆびで さわって みつけよう</span>
      </div>

      <AudioControls text={config.prompt} lang="ja-JP" pitch={voicePitch} />

      <p className="text-center font-extrabold text-slate-800 text-base sm:text-lg">{config.prompt}</p>

      {config.type === 'math_ten_box' && (
        <MathTenBoxDiscovery data={config.data} difficultyTag={difficultyTag} onComplete={onComplete} />
      )}
      {config.type === 'hiragana_overlay' && (
        <HiraganaOverlayDiscovery data={config.data} onComplete={onComplete} />
      )}
      {config.type === 'clock_room' && <ClockRoomDiscovery data={config.data} onComplete={onComplete} />}
      {config.type === 'sentence_blocks' && (
        <SentenceBlocksDiscovery data={config.data} onComplete={onComplete} />
      )}
    </motion.div>
  );
}

function MathTenBoxDiscovery({
  data,
  difficultyTag,
  onComplete,
}: {
  data: Record<string, unknown>;
  difficultyTag?: string;
  onComplete: () => void;
}) {
  const isSubtraction = difficultyTag === 'sub_remain' || difficultyTag === 'sub_diff';
  const leftCount = Math.min(10, Math.max(0, Number(data.left_count ?? 7)));
  const rightCount = Math.min(10, Math.max(0, Number(data.right_count ?? 3)));
  const boxCap = Math.max(5, Number(data.box_capacity ?? 10));

  const [steps, setSteps] = useState(0);

  if (isSubtraction) {
    const targetTakes = Math.max(1, Math.min(leftCount, rightCount));
    const remaining = Math.max(0, leftCount - steps);
    const discovered = steps >= targetTakes;

    const takeOne = () => {
      if (steps < targetTakes) {
        setSteps((s) => s + 1);
        playSparkleChime('tap');
      }
    };

    return (
      <div className="flex flex-col items-center gap-4 w-full">
        <div className="w-full rounded-2xl bg-rose-50 border-2 border-rose-200 p-4">
          <div className="text-xs font-bold text-rose-600 mb-2">
            🍓 いちごを {targetTakes}こ タップして よけてみよう（いま のこり {remaining}こ）
          </div>
          <div className="flex flex-wrap justify-center gap-2 min-h-14">
            {Array.from({ length: leftCount }, (_, i) => {
              const taken = i >= remaining;
              return (
                <button
                  key={i}
                  type="button"
                  disabled={taken}
                  onClick={takeOne}
                  className={`w-12 h-12 rounded-2xl border-2 flex items-center justify-center text-2xl transition-all ${
                    taken
                      ? 'bg-slate-100 border-dashed border-slate-300 opacity-30'
                      : 'bg-white border-rose-300 shadow cursor-pointer'
                  }`}
                >
                  🍓
                </button>
              );
            })}
          </div>
        </div>

        {discovered && (
          <motion.div
            initial={{ opacity: 0, y: 8 }}
            animate={{ opacity: 1, y: 0 }}
            className="flex flex-col items-center gap-3 w-full"
          >
            <div className="px-4 py-2 rounded-2xl bg-emerald-100 text-emerald-900 font-extrabold text-base text-center">
              💡 ゆびで うごかして みえたね！ のこりの いちごを かぞえて リベンジしよう！
            </div>
            <button
              type="button"
              onClick={() => {
                playSparkleChime('correct');
                onComplete();
              }}
              className="fuwa-btn px-8 py-3.5 rounded-full bg-gradient-to-r from-amber-400 to-orange-500 text-white font-extrabold text-lg shadow-lg cursor-pointer"
            >
              🔥 わかった！ リベンジに ちょうせん！
            </button>
          </motion.div>
        )}
      </div>
    );
  }

  // Zero / counting / addition: ALWAYS require at least 1 active finger tap
  const maxMovable = Math.min(rightCount, Math.max(0, boxCap - leftCount));
  const isTapToCountMode = maxMovable === 0;
  const tapTargets = Math.max(1, leftCount || 3);
  const inBox = isTapToCountMode ? Math.min(leftCount, steps) : leftCount + steps;
  const outside = isTapToCountMode ? Math.max(0, tapTargets - steps) : Math.max(0, rightCount - steps);
  const discovered = isTapToCountMode ? steps >= tapTargets : steps >= maxMovable;

  const moveOne = () => {
    if (isTapToCountMode) {
      if (steps < tapTargets) {
        setSteps((s) => s + 1);
        playSparkleChime('tap');
      }
      return;
    }
    if (steps < maxMovable) {
      setSteps((s) => s + 1);
      playSparkleChime('tap');
    }
  };

  return (
    <div className="flex flex-col items-center gap-4 w-full">
      <div className="w-full rounded-2xl bg-rose-50 border-2 border-rose-200 p-4">
        <div className="text-xs font-bold text-rose-600 mb-2">
          🍓 {boxCap}の はこ（いま {inBox}こ）
        </div>
        <div className="grid grid-cols-5 gap-2">
          {Array.from({ length: boxCap }, (_, i) => (
            <div
              key={i}
              className={`h-12 rounded-xl flex items-center justify-center text-2xl border-2 transition-all ${
                i < inBox ? 'bg-white border-rose-300 shadow-sm' : 'bg-rose-100/50 border-dashed border-rose-300'
              }`}
            >
              {i < inBox ? '🍓' : ''}
            </div>
          ))}
        </div>
      </div>

      <div className="flex flex-col items-center gap-2">
        <div className="text-sm font-bold text-slate-600">
          {isTapToCountMode
            ? `🍓 いちごを タップして かずを たしかめよう！（あと ${outside}かい）`
            : `そとの いちご（あと ${outside}こ）— タップして はこに いれよう！`}
        </div>
        <div className="flex flex-wrap justify-center gap-2 min-h-14">
          {Array.from({ length: outside }, (_, i) => (
            <motion.button
              key={i}
              type="button"
              whileHover={{ scale: 1.12 }}
              whileTap={{ scale: 0.9 }}
              onClick={moveOne}
              className="w-12 h-12 rounded-2xl bg-white border-2 border-rose-300 shadow flex items-center justify-center text-2xl cursor-pointer"
            >
              🍓
            </motion.button>
          ))}
        </div>
      </div>

      {discovered && (
        <motion.div
          initial={{ opacity: 0, y: 8 }}
          animate={{ opacity: 1, y: 0 }}
          className="flex flex-col items-center gap-3 w-full"
        >
          <div className="px-4 py-2 rounded-2xl bg-emerald-100 text-emerald-900 font-extrabold text-base text-center">
            {inBox === boxCap
              ? `💡 はこが ${boxCap}こ まんたん！ そとに ${outside}こ あるね！ いくつになるか リベンジしよう！`
              : `💡 はこの いちごを じぶんで たしかめたね！ さあ リベンジしよう！`}
          </div>
          <button
            type="button"
            onClick={() => {
              playSparkleChime('correct');
              onComplete();
            }}
            className="fuwa-btn px-8 py-3.5 rounded-full bg-gradient-to-r from-amber-400 to-orange-500 text-white font-extrabold text-lg shadow-lg cursor-pointer"
          >
            🔥 わかった！ リベンジに ちょうせん！
          </button>
        </motion.div>
      )}
    </div>
  );
}

function HiraganaOverlayDiscovery({ data, onComplete }: { data: Record<string, unknown>; onComplete: () => void }) {
  const targetChar = String(data.target_char ?? 'ぬ');
  const peerChar = String(data.peer_char ?? 'め');
  const hintFocus = String(data.hint_focus ?? 'しっぽの くるん が あるかな？');
  const [overlap, setOverlap] = useState(0);
  const [discovered, setDiscovered] = useState(false);

  const handleSlide = (val: number) => {
    setOverlap(val);
    if (val >= 75) {
      setDiscovered(true);
    }
  };

  const offsetPx = ((100 - overlap) / 100) * 62;

  return (
    <div className="flex flex-col items-center gap-4 w-full">
      <div className="relative w-64 h-44 rounded-3xl bg-white border-2 border-purple-200 flex items-center justify-center overflow-hidden shadow-inner">
        <span
          style={{ transform: `translateX(${-offsetPx}px)` }}
          className="absolute text-8xl font-black text-pink-500/80 transition-transform"
        >
          {targetChar}
        </span>
        <span
          style={{ transform: `translateX(${offsetPx}px)` }}
          className="absolute text-8xl font-black text-sky-500/75 transition-transform"
        >
          {peerChar}
        </span>
      </div>

      <div className="w-full max-w-xs flex flex-col items-center gap-2">
        <label className="text-sm font-bold text-slate-600">
          👆 ゆびで うごかして 2つの もじを かさねてみよう（{overlap}%）
        </label>
        <input
          type="range"
          min={0}
          max={100}
          value={overlap}
          onChange={(e) => handleSlide(Number(e.target.value))}
          className="w-full accent-pink-500 h-3 cursor-pointer"
        />
      </div>

      {discovered && (
        <motion.div initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} className="flex flex-col items-center gap-3">
          <div className="px-4 py-2 rounded-2xl bg-emerald-100 text-emerald-900 font-extrabold text-sm sm:text-base text-center">
            💡 ちがい みーつけた！ {hintFocus}
          </div>
          <button
            type="button"
            onClick={() => {
              playSparkleChime('correct');
              onComplete();
            }}
            className="fuwa-btn px-8 py-3.5 rounded-full bg-gradient-to-r from-pink-500 to-purple-500 text-white font-extrabold text-lg shadow-lg cursor-pointer"
          >
            🔥 わかった！ リベンジに ちょうせん！
          </button>
        </motion.div>
      )}
    </div>
  );
}

function ClockRoomDiscovery({ data, onComplete }: { data: Record<string, unknown>; onComplete: () => void }) {
  const roomHour = Number(data.room_hour ?? 3);
  const nextHour = Number(data.next_hour ?? 4);
  const [minute, setMinute] = useState(0);
  const [discovered, setDiscovered] = useState(false);

  const handleSlide = (val: number) => {
    setMinute(val);
    if (val >= 30) {
      setDiscovered(true);
    }
  };

  return (
    <div className="flex flex-col items-center gap-4 w-full">
      <ClockFace hour={roomHour} minute={minute} highlightRoomHour={roomHour} size={200} />

      <div className="w-full max-w-xs flex flex-col items-center gap-2">
        <label className="text-sm font-bold text-slate-700">
          👆 はりを うごかしてみよう（{roomHour}じ {minute}ふん）
        </label>
        <input
          type="range"
          min={0}
          max={55}
          step={5}
          value={minute}
          onChange={(e) => handleSlide(Number(e.target.value))}
          className="w-full accent-amber-500 h-3 cursor-pointer"
        />
      </div>

      {discovered && (
        <motion.div initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} className="flex flex-col items-center gap-3">
          <div className="px-4 py-2 rounded-2xl bg-emerald-100 text-emerald-900 font-extrabold text-sm sm:text-base text-center">
            💡 きいろの ゾーン（{nextHour}の せんに つくまで）は ずっと「{roomHour}じの へや」だね！
          </div>
          <button
            type="button"
            onClick={() => {
              playSparkleChime('correct');
              onComplete();
            }}
            className="fuwa-btn px-8 py-3.5 rounded-full bg-gradient-to-r from-violet-500 to-indigo-500 text-white font-extrabold text-lg shadow-lg cursor-pointer"
          >
            🔥 わかった！ リベンジに ちょうせん！
          </button>
        </motion.div>
      )}
    </div>
  );
}

function SentenceBlocksDiscovery({ data, onComplete }: { data: Record<string, unknown>; onComplete: () => void }) {
  const blocks = [
    { key: 'who', tag: 'だれが？', value: String(data.who ?? '🐶 いぬ が'), color: 'bg-sky-100 border-sky-300 text-sky-900' },
    { key: 'what', tag: 'なにを？', value: String(data.what ?? '🍖 にく を'), color: 'bg-pink-100 border-pink-300 text-pink-900' },
    { key: 'action', tag: 'どうする？', value: String(data.action ?? '😋 たべる'), color: 'bg-amber-100 border-amber-300 text-amber-900' },
  ];
  const [opened, setOpened] = useState<string[]>([]);

  const toggleBlock = (key: string) => {
    if (!opened.includes(key)) {
      playSparkleChime('tap');
      setOpened((prev) => [...prev, key]);
    }
  };

  const allOpened = opened.length === blocks.length;

  return (
    <div className="flex flex-col items-center gap-4 w-full">
      <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 w-full">
        {blocks.map((b) => {
          const isOpen = opened.includes(b.key);
          return (
            <button
              key={b.key}
              type="button"
              onClick={() => toggleBlock(b.key)}
              className={`fuwa-btn rounded-2xl p-4 border-2 flex flex-col items-center gap-2 shadow-sm cursor-pointer ${
                isOpen ? b.color : 'bg-white border-dashed border-slate-300 text-slate-500'
              }`}
            >
              <span className="text-xs font-extrabold">{b.tag}</span>
              <span className="text-xl font-black">{isOpen ? b.value : '👆 タップ！'}</span>
            </button>
          );
        })}
      </div>

      {allOpened && (
        <motion.div initial={{ opacity: 0, y: 6 }} animate={{ opacity: 1, y: 0 }} className="flex flex-col items-center gap-3">
          <div className="px-4 py-2 rounded-2xl bg-emerald-100 text-emerald-900 font-extrabold text-base text-center">
            💡 え が うかんだね！「{blocks.map((b) => b.value).join(' ')}」
          </div>
          <button
            type="button"
            onClick={() => {
              playSparkleChime('correct');
              onComplete();
            }}
            className="fuwa-btn px-8 py-3.5 rounded-full bg-gradient-to-r from-emerald-500 to-teal-500 text-white font-extrabold text-lg shadow-lg cursor-pointer"
          >
            🔥 わかった！ リベンジに ちょうせん！
          </button>
        </motion.div>
      )}
    </div>
  );
}
