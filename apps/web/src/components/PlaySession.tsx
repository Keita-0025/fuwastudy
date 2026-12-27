import { useEffect, useRef, useState } from 'react';
import { motion, AnimatePresence } from 'framer-motion';
import type {
  AttemptInput,
  GachaItem,
  PlaySession as PlaySessionData,
  StrokePoint,
  ThemeId,
} from '../types/api';
import { THEME_PALETTES } from '../lib/themes';
import { playSparkleChime, speakQuestion, stopSpeaking } from '../lib/audio';
import { enqueueAttempt, flushAttemptQueue } from '../lib/offlineQueue';
import { apiClient } from '../lib/apiClient';
import { MascotStage } from './MascotStage';
import { AudioControls } from './AudioControls';
import { ClockFace } from './ClockFace';
import { HandwritingCanvas } from './HandwritingCanvas';
import { DiscoveryReview } from './DiscoveryReview';

interface PlaySessionProps {
  session: PlaySessionData;
  themeId: ThemeId;
  customMascotUrl?: string | null;
  customMascotName?: string | null;
  equippedAccessories: string[];
  catalog: GachaItem[];
  onFinish: (summary: { stonesEarned: number; retreated: boolean; unlockedLetters: string[] }) => void;
  onExit: () => void;
}

export function PlaySession({
  session,
  themeId,
  customMascotUrl,
  customMascotName,
  equippedAccessories,
  catalog,
  onFinish,
  onExit,
}: PlaySessionProps) {
  const palette = THEME_PALETTES[themeId];
  const [index, setIndex] = useState(0);
  const [mood, setMood] = useState<'idle' | 'happy' | 'cheer' | 'thinking'>('cheer');
  const [banner, setBanner] = useState<string>('');
  const [inDiscovery, setInDiscovery] = useState<boolean>(
    () => session.mode === 'revenge' && Boolean(session.questions[0]?.discovery),
  );
  const [discoveryDoneForQ, setDiscoveryDoneForQ] = useState(false);
  const [missesOnCurrent, setMissesOnCurrent] = useState(0);
  const [isTransitioning, setIsTransitioning] = useState(false);
  const [stonesEarned, setStonesEarned] = useState(0);
  const [unlockedLetters, setUnlockedLetters] = useState<string[]>([]);
  const [retreated, setRetreated] = useState(false);
  const [completed, setCompleted] = useState(false);
  const [hwSubmitting, setHwSubmitting] = useState(false);
  const [hwFeedback, setHwFeedback] = useState('');
  const questionStartRef = useRef<number>(Date.now());
  const transitionTimerRef = useRef<number | null>(null);

  const currentQ = session.questions[index];
  const isTestMode = session.mode !== 'practice';

  useEffect(() => {
    return () => {
      if (transitionTimerRef.current !== null) {
        window.clearTimeout(transitionTimerRef.current);
      }
      stopSpeaking();
    };
  }, []);

  useEffect(() => {
    if (!currentQ || completed || retreated || inDiscovery) return;
    questionStartRef.current = Date.now();
    setBanner('');
    setHwFeedback('');
    if (!currentQ.audio_off) {
      void speakQuestion({
        text: currentQ.speak_text,
        lang: currentQ.speak_lang,
        audioUrl: currentQ.audio_url,
        pitch: palette.voicePitch,
      });
    }
    return () => stopSpeaking();
  }, [currentQ, completed, retreated, inDiscovery, palette.voicePitch]);

  const sendAttemptAsync = (attempt: AttemptInput) => {
    void enqueueAttempt(attempt).then(() =>
      flushAttemptQueue(async (batch) => {
        const res = await apiClient.submitAttemptBatch(batch);
        if (res.total_stones_awarded > 0) {
          setStonesEarned((s) => s + res.total_stones_awarded);
        }
        if (res.unlocked_letter_ids.length > 0) {
          setUnlockedLetters(res.unlocked_letter_ids);
        }
      }).catch(() => undefined),
    );
  };

  const advanceOrComplete = () => {
    setMissesOnCurrent(0);
    setDiscoveryDoneForQ(false);
    setIsTransitioning(false);
    const nextIdx = index + 1;
    if (nextIdx >= session.questions.length) {
      setInDiscovery(false);
      playSparkleChime('fanfare');
      setCompleted(true);
    } else {
      setIndex(nextIdx);
      setInDiscovery(session.mode === 'revenge' && Boolean(session.questions[nextIdx]?.discovery));
    }
  };

  const scheduleNext = (delayMs: number) => {
    setIsTransitioning(true);
    if (transitionTimerRef.current !== null) {
      window.clearTimeout(transitionTimerRef.current);
    }
    transitionTimerRef.current = window.setTimeout(() => {
      transitionTimerRef.current = null;
      setMood('cheer');
      advanceOrComplete();
    }, delayMs);
  };

  const effectiveMode = () => {
    if (discoveryDoneForQ && session.mode !== 'practice') {
      return 'revenge' as const;
    }
    return session.mode;
  };

  const handleOptionSelect = (optionId: string) => {
    if (!currentQ || inDiscovery || isTransitioning) return;
    const responseMs = Math.max(1, Date.now() - questionStartRef.current);

    if (isTestMode && responseMs < 500) {
      playSparkleChime('gentle');
      setMood('thinking');
      setBanner('⏳ じっくり みてから えらぼうね！');
      return;
    }

    const isCorrect = optionId === currentQ.answer_id;
    const modeToSend = effectiveMode();
    const attempt: AttemptInput = {
      client_event_id: `ev_${session.session_id}_${index}_${Date.now()}_${Math.random().toString(36).slice(2, 7)}`,
      session_id: session.session_id,
      question_id: currentQ.id,
      skill_id: currentQ.skill_id,
      subject_id: currentQ.subject_id,
      mode: modeToSend,
      selected_id: optionId,
      expected_id: currentQ.answer_id,
      is_correct: isCorrect,
      response_ms: responseMs,
      used_hint: false,
      discovery_completed: discoveryDoneForQ,
      difficulty_tag: currentQ.difficulty_tag,
      answered_at: new Date().toISOString(),
    };
    sendAttemptAsync(attempt);

    if (isCorrect) {
      playSparkleChime('correct');
      setMood('happy');
      const localBonus = modeToSend === 'revenge' ? 30 : modeToSend === 'crown_test' || modeToSend === 'surprise_mastery' ? 50 : 5;
      setBanner(`✨ やったね！きらきら せいかい！（💎+${localBonus}）`);
      scheduleNext(650);
    } else {
      playSparkleChime('gentle');
      setMood('thinking');
      const nextMiss = missesOnCurrent + 1;
      setMissesOnCurrent(nextMiss);
      if (nextMiss >= 2) {
        setBanner('🌟 きょうは ここまで よく がんばったね！あしたの リベンジに しよう！');
        setRetreated(true);
      } else if (currentQ.discovery) {
        setBanner('🔍 おしい！ひみつの こうりゃく タイムで みつけよう！');
        setInDiscovery(true);
      } else {
        setBanner('🌈 もういっかい おとを きいて チャレンジしてみよう！');
      }
    }
  };

  const handleHandwritingSubmit = async (strokes: StrokePoint[][], imageDataUrl: string) => {
    if (!currentQ || hwSubmitting || isTransitioning) return;
    setHwSubmitting(true);
    const responseMs = Math.max(500, Date.now() - questionStartRef.current);
    const guideMode = isTestMode || discoveryDoneForQ ? 'blank' : (currentQ.handwriting_guide || 'trace');
    const modeToSend = effectiveMode();
    try {
      const evalRes = await apiClient.evaluateHandwriting({
        skill_id: currentQ.skill_id,
        target_char: currentQ.handwriting_char || '',
        guide_mode: guideMode,
        strokes,
        image_data_url: imageDataUrl,
      });
      setHwFeedback(evalRes.feedback);
      const attempt: AttemptInput = {
        client_event_id: `ev_hw_${session.session_id}_${index}_${Date.now()}`,
        session_id: session.session_id,
        question_id: currentQ.id,
        skill_id: currentQ.skill_id,
        subject_id: currentQ.subject_id,
        mode: modeToSend,
        selected_id: evalRes.passed ? 'handwriting_pass' : 'handwriting_retry',
        expected_id: currentQ.answer_id,
        is_correct: evalRes.passed,
        response_ms: responseMs,
        used_hint: guideMode === 'trace',
        discovery_completed: discoveryDoneForQ,
        handwriting_id: evalRes.handwriting_id,
        difficulty_tag: 'handwriting',
        answered_at: new Date().toISOString(),
      };
      sendAttemptAsync(attempt);

      if (evalRes.passed) {
        playSparkleChime('correct');
        setMood('happy');
        setBanner(`✨ ${evalRes.feedback}（${evalRes.score}てん）`);
        scheduleNext(700);
      } else {
        playSparkleChime('gentle');
        setMood('thinking');
        const nextMiss = missesOnCurrent + 1;
        setMissesOnCurrent(nextMiss);
        if (nextMiss >= 2) {
          setRetreated(true);
        } else if (currentQ.discovery) {
          setBanner('🔍 おしい！かたちの ちがいを ゆびで みつけてみよう！');
          setInDiscovery(true);
        }
      }
    } catch {
      setHwFeedback('おっと！もういちど「できた！」をおしてみてね。');
    } finally {
      setHwSubmitting(false);
    }
  };

  if (retreated || completed) {
    return (
      <div className={`fuwa-kid-noselect min-h-screen bg-gradient-to-br ${palette.bgGradient} flex items-center justify-center p-4`}>
        <motion.div
          initial={{ opacity: 0, scale: 0.92 }}
          animate={{ opacity: 1, scale: 1 }}
          className="fuwa-glass rounded-3xl p-8 max-w-md w-full flex flex-col items-center gap-5 text-center"
        >
          <MascotStage
            themeId={themeId}
            customMascotUrl={customMascotUrl}
            customMascotName={customMascotName}
            equippedAccessories={equippedAccessories}
            catalog={catalog}
            mood="happy"
            speechBubble={
              retreated
                ? 'きょう できた ぶんの ほしのしずくは しっかり まもったよ！あした また リベンジしようね！'
                : 'すごいよ！さいごまで きらきら クリア！'
            }
          />
          <h2 className="text-2xl font-black text-slate-800">
            {retreated ? '🌙 きれいにてったい！よくがんばったね' : '👑 ぼうけん クリア！'}
          </h2>
          <div className="px-6 py-3 rounded-2xl bg-amber-100 border-2 border-amber-300 text-amber-900 font-black text-xl">
            💎 ほしのしずく +{stonesEarned}
          </div>
          <button
            type="button"
            onClick={() => onFinish({ stonesEarned, retreated, unlockedLetters })}
            className="fuwa-btn w-full py-4 rounded-2xl bg-gradient-to-r from-pink-500 to-purple-500 text-white font-black text-lg shadow-xl cursor-pointer"
          >
            🏠 おへやへ もどる
          </button>
        </motion.div>
      </div>
    );
  }

  if (!currentQ) {
    return (
      <div className={`min-h-screen bg-gradient-to-br ${palette.bgGradient} flex items-center justify-center p-4`}>
        <div className="fuwa-glass rounded-3xl p-8 max-w-md text-center flex flex-col gap-4">
          <div className="text-5xl">🌟</div>
          <p className="font-black text-slate-800">いま ちょうせんできる もんだいは ぜんぶ クリアずみだよ！</p>
          <button
            type="button"
            onClick={onExit}
            className="fuwa-btn py-3 px-6 rounded-full bg-pink-500 text-white font-black cursor-pointer"
          >
            🏠 おへやへ もどる
          </button>
        </div>
      </div>
    );
  }

  const modeLabel =
    session.mode === 'crown_test'
      ? '👑 おうかんチャレンジ（ノーヒント）'
      : session.mode === 'revenge'
        ? '🔥 リベンジ・ミニテスト'
        : session.mode === 'surprise_mastery'
          ? '⭐ ぬきうち マスターかくにん'
          : '🌱 れんしゅうタイム';

  const isPictureOnlyChoice = currentQ.format === 'sentence_picture';
  const isThinkingAudioChoice = currentQ.format === 'thinking_choice';

  return (
    <div className={`fuwa-kid-noselect min-h-screen bg-gradient-to-br ${palette.bgGradient} p-4 sm:p-6 flex flex-col items-center`}>
      <div className="w-full max-w-2xl flex items-center justify-between gap-2 mb-4">
        <button
          type="button"
          onClick={onExit}
          className="fuwa-btn px-4 py-2 rounded-full bg-white/90 text-slate-700 font-extrabold text-sm shadow cursor-pointer"
        >
          ← おへや
        </button>
        <div className="px-4 py-1.5 rounded-full bg-white/90 text-slate-800 font-extrabold text-xs sm:text-sm shadow">
          {modeLabel}
        </div>
        <div className="px-3.5 py-1.5 rounded-full bg-amber-400 text-white font-black text-sm shadow">
          {index + 1} / {session.questions.length}
        </div>
      </div>

      <div className="w-full max-w-2xl h-3 rounded-full bg-white/70 overflow-hidden mb-5 shadow-inner">
        <div
          style={{ width: `${((index + 1) / session.questions.length) * 100}%` }}
          className="h-full bg-gradient-to-r from-pink-400 via-fuchsia-400 to-sky-400 transition-all duration-300"
        />
      </div>

      <div className="mb-4">
        <MascotStage
          compact
          themeId={themeId}
          customMascotUrl={customMascotUrl}
          customMascotName={customMascotName}
          equippedAccessories={equippedAccessories}
          catalog={catalog}
          mood={mood}
          speechBubble={banner || (discoveryDoneForQ ? '🔥 わかったね！もういちど チャレンジ！' : 'おうえんしてるよ！')}
        />
      </div>

      <AnimatePresence mode="wait">
        {inDiscovery && currentQ.discovery ? (
          <DiscoveryReview
            key={`disc-${currentQ.id}`}
            config={currentQ.discovery}
            difficultyTag={currentQ.difficulty_tag}
            voicePitch={palette.voicePitch}
            onComplete={() => {
              setInDiscovery(false);
              setDiscoveryDoneForQ(true);
              questionStartRef.current = Date.now();
              setBanner('🔥 さあ、ノーヒントで もういちど チャレンジ！');
            }}
          />
        ) : (
          <motion.div
            key={currentQ.id + '_' + index}
            initial={{ opacity: 0, y: 12 }}
            animate={{ opacity: 1, y: 0 }}
            exit={{ opacity: 0, y: -12 }}
            className="fuwa-glass rounded-3xl p-5 sm:p-7 w-full max-w-2xl flex flex-col items-center gap-5"
          >
            <AudioControls
              text={currentQ.speak_text}
              lang={currentQ.speak_lang}
              audioUrl={currentQ.audio_url}
              pitch={palette.voicePitch}
              disabled={currentQ.audio_off}
            />

            {currentQ.format === 'clock_read' && currentQ.clock_hour != null ? (
              <ClockFace hour={currentQ.clock_hour} minute={currentQ.clock_minute ?? 0} size={200} />
            ) : (
              currentQ.visual_emoji && (
                <div className="text-6xl sm:text-7xl select-none drop-shadow-sm">{currentQ.visual_emoji}</div>
              )
            )}

            <h2 className="text-xl sm:text-2xl font-black text-slate-800 text-center leading-relaxed">
              {currentQ.prompt}
            </h2>

            {currentQ.format === 'handwriting' ? (
              <HandwritingCanvas
                targetChar={currentQ.handwriting_char || ''}
                guideMode={isTestMode || discoveryDoneForQ ? 'blank' : (currentQ.handwriting_guide || 'trace')}
                expectedStrokes={currentQ.expected_strokes}
                submitting={hwSubmitting || isTransitioning}
                feedback={hwFeedback}
                onSubmit={(strokes, dataUrl) => void handleHandwritingSubmit(strokes, dataUrl)}
              />
            ) : (
              <div className="grid grid-cols-2 gap-3 sm:gap-4 w-full">
                {currentQ.options.map((opt) => (
                  <div key={opt.id} className="relative flex flex-col">
                    <button
                      type="button"
                      disabled={isTransitioning}
                      aria-label={opt.label}
                      onClick={() => handleOptionSelect(opt.id)}
                      className="fuwa-btn w-full min-h-24 sm:min-h-28 rounded-3xl bg-white hover:bg-pink-50 border-3 border-pink-200 hover:border-pink-400 shadow-md p-4 flex flex-col items-center justify-center gap-1.5 cursor-pointer disabled:opacity-60"
                    >
                      {opt.emoji && (
                        <span className={isPictureOnlyChoice ? 'text-5xl sm:text-6xl' : 'text-3xl sm:text-4xl'}>
                          {opt.emoji}
                        </span>
                      )}
                      {!isPictureOnlyChoice && (
                        <span className="text-xl sm:text-2xl font-black text-slate-800 text-center">
                          {opt.label}
                        </span>
                      )}
                    </button>
                    {isThinkingAudioChoice && (
                      <button
                        type="button"
                        aria-label={`${opt.label}をよみあげる`}
                        onClick={() =>
                          void speakQuestion({
                            text: opt.speak_text || opt.label,
                            lang: 'ja-JP',
                            pitch: palette.voicePitch,
                          })
                        }
                        className="absolute top-2 right-2 w-8 h-8 rounded-full bg-sky-100 text-sky-700 text-sm font-bold shadow-sm cursor-pointer"
                      >
                        🔊
                      </button>
                    )}
                  </div>
                ))}
              </div>
            )}
          </motion.div>
        )}
      </AnimatePresence>
    </div>
  );
}
