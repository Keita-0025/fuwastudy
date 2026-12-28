import { AnimatePresence, motion } from 'framer-motion';
import { useEffect, useRef, useState } from 'react';
import {
  computeLocalStoneReward,
  computeSessionProgressPct,
  didUseHandwritingHint,
  evaluateMissOutcome,
  getSessionModeLabel,
  isQuestionAudioDisabled,
  isRapidTapBlocked,
  resolveEffectiveAttemptMode,
  resolveHandwritingGuideMode,
  shouldStartInDiscovery,
} from '../domain/pdcaSession';
import { apiClient } from '../lib/apiClient';
import { playSparkleChime, speakQuestion, stopSpeaking } from '../lib/audio';
import {
  loadAudioPreferences,
  subscribeAudioPreferences,
  updateAudioPreferences,
} from '../lib/audioPreferences';
import { enqueueAttempt, flushAttemptQueue } from '../lib/offlineQueue';
import { THEME_PALETTES } from '../lib/themes';
import type {
  AttemptInput,
  GachaItem,
  HandwritingGuideMode,
  MilestoneAward,
  PlaySession as PlaySessionData,
  QuestionItem,
  SessionMode,
  StrokePoint,
  ThemeId,
} from '../types/api';
import { AudioControls } from './AudioControls';
import { ClockFace } from './ClockFace';
import { DiscoveryReview } from './DiscoveryReview';
import { HandwritingCanvas } from './HandwritingCanvas';
import { MascotStage } from './MascotStage';

function mergeUniqueMilestones(
  prev: MilestoneAward[],
  incoming: MilestoneAward[],
): MilestoneAward[] {
  const seen = new Set(prev.map((m) => m.id));
  const added = incoming.filter((m) => !seen.has(m.id));
  return added.length > 0 ? [...prev, ...added] : prev;
}

interface PlaySessionProps {
  session: PlaySessionData;
  themeId: ThemeId;
  customMascotUrl?: string | null;
  customMascotName?: string | null;
  equippedAccessories: string[];
  catalog: GachaItem[];
  dailyPracticeStonesEarned?: number;
  dailyPracticeStonesLimit?: number;
  bgmEnabled?: boolean;
  onToggleBgm?: () => void;
  onQuestionAudioOffChange?: (audioOff: boolean) => void;
  onFinish: (summary: {
    stonesEarned: number;
    retreated: boolean;
    unlockedLetters: string[];
    milestoneAwards: MilestoneAward[];
  }) => void;
  onExit: (milestoneAwards?: MilestoneAward[]) => void;
}

function SessionFinishedCard({
  bgGradient,
  themeId,
  customMascotUrl,
  customMascotName,
  equippedAccessories,
  catalog,
  retreated,
  stonesEarned,
  practiceCapped,
  milestoneAwards,
  onDone,
}: {
  bgGradient: string;
  themeId: ThemeId;
  customMascotUrl?: string | null;
  customMascotName?: string | null;
  equippedAccessories: string[];
  catalog: GachaItem[];
  retreated: boolean;
  stonesEarned: number;
  practiceCapped: boolean;
  milestoneAwards: MilestoneAward[];
  onDone: () => void;
}) {
  return (
    <div
      className={`fuwa-kid-noselect min-h-screen bg-gradient-to-br ${bgGradient} flex items-center justify-center p-4`}
    >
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
        {practiceCapped && (
          <div className="px-4 py-2 rounded-2xl bg-sky-100 text-sky-800 text-xs font-black">
            🌟 きょうの れんしゅう 💎 は まんたん！テストや リベンジで もっと ゲットできるよ♪
          </div>
        )}
        {milestoneAwards.length > 0 && (
          <div className="w-full flex flex-col gap-1.5">
            {milestoneAwards.map((m) => (
              <div
                key={m.id}
                className="px-4 py-2 rounded-2xl bg-purple-100 border border-purple-200 text-purple-900 text-xs font-black"
              >
                🏆 {m.title}（💎+{m.stones_awarded}）
              </div>
            ))}
          </div>
        )}
        <button
          type="button"
          onClick={onDone}
          className="fuwa-btn w-full py-4 rounded-2xl bg-gradient-to-r from-pink-500 to-purple-500 text-white font-black text-lg shadow-xl cursor-pointer"
        >
          🏠 おへやへ もどる
        </button>
      </motion.div>
    </div>
  );
}

function EmptySessionCard({ bgGradient, onExit }: { bgGradient: string; onExit: () => void }) {
  return (
    <div
      className={`min-h-screen bg-gradient-to-br ${bgGradient} flex items-center justify-center p-4`}
    >
      <div className="fuwa-glass rounded-3xl p-8 max-w-md text-center flex flex-col gap-4">
        <div className="text-5xl">🌟</div>
        <p className="font-black text-slate-800">
          いま ちょうせんできる もんだいは ぜんぶ クリアずみだよ！
        </p>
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

function QuestionOptionsGrid({
  question,
  isTransitioning,
  sessionMode,
  onSelectOption,
}: {
  question: QuestionItem;
  isTransitioning: boolean;
  sessionMode: SessionMode;
  onSelectOption: (optionId: string) => void;
}) {
  const isPictureOnlyChoice = question.format === 'sentence_picture';
  const isThinkingAudioChoice =
    question.format === 'thinking_choice' && !isQuestionAudioDisabled(question);

  return (
    <div className="grid grid-cols-2 gap-3 sm:gap-4 w-full">
      {question.options.map((opt) => (
        <div key={opt.id} className="relative flex flex-col">
          <button
            type="button"
            disabled={isTransitioning}
            aria-label={opt.label}
            onClick={() => onSelectOption(opt.id)}
            className="fuwa-btn w-full min-h-24 sm:min-h-28 rounded-3xl bg-white hover:bg-pink-50 border-3 border-pink-200 hover:border-pink-400 shadow-md p-4 flex flex-col items-center justify-center gap-1.5 cursor-pointer disabled:opacity-60"
          >
            {opt.emoji && (
              <span
                className={isPictureOnlyChoice ? 'text-5xl sm:text-6xl' : 'text-3xl sm:text-4xl'}
              >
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
                  text: opt.speak_text?.trim() || opt.label,
                  lang: 'ja-JP',
                  sessionMode,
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
  );
}

function QuestionVisual({ question }: { question: QuestionItem }) {
  if (question.format === 'clock_read' && question.clock_hour != null) {
    return <ClockFace hour={question.clock_hour} minute={question.clock_minute ?? 0} size={200} />;
  }
  if (question.visual_emoji) {
    return (
      <div className="text-6xl sm:text-7xl select-none drop-shadow-sm">{question.visual_emoji}</div>
    );
  }
  return null;
}

function QuestionCard({
  question,
  index,
  sessionMode,
  guideMode,
  hwSubmitting,
  hwFeedback,
  isTransitioning,
  onSelectOption,
  onSubmitHandwriting,
}: {
  question: QuestionItem;
  index: number;
  sessionMode: SessionMode;
  guideMode: HandwritingGuideMode;
  hwSubmitting: boolean;
  hwFeedback: string;
  isTransitioning: boolean;
  onSelectOption: (optionId: string) => void;
  onSubmitHandwriting: (strokes: StrokePoint[][], dataUrl: string) => void;
}) {
  return (
    <motion.div
      key={`${question.id}_${index}`}
      initial={{ opacity: 0, y: 12 }}
      animate={{ opacity: 1, y: 0 }}
      exit={{ opacity: 0, y: -12 }}
      className="fuwa-glass rounded-3xl p-5 sm:p-7 w-full max-w-2xl flex flex-col items-center gap-5"
    >
      <AudioControls
        text={question.speak_text}
        lang={question.speak_lang}
        sessionMode={sessionMode}
        disabled={isQuestionAudioDisabled(question)}
      />

      <QuestionVisual question={question} />

      <h2 className="text-xl sm:text-2xl font-black text-slate-800 text-center leading-relaxed">
        {question.prompt}
      </h2>

      {question.format === 'handwriting' ? (
        <HandwritingCanvas
          targetChar={question.handwriting_char || ''}
          guideMode={guideMode}
          expectedStrokes={question.expected_strokes}
          submitting={hwSubmitting || isTransitioning}
          feedback={hwFeedback}
          onSubmit={onSubmitHandwriting}
        />
      ) : (
        <QuestionOptionsGrid
          question={question}
          isTransitioning={isTransitioning}
          sessionMode={sessionMode}
          onSelectOption={onSelectOption}
        />
      )}
    </motion.div>
  );
}

export function PlaySession({
  session,
  themeId,
  customMascotUrl,
  customMascotName,
  equippedAccessories,
  catalog,
  dailyPracticeStonesEarned = 0,
  dailyPracticeStonesLimit = 15,
  bgmEnabled,
  onToggleBgm,
  onQuestionAudioOffChange,
  onFinish,
  onExit,
}: PlaySessionProps) {
  const palette = THEME_PALETTES[themeId];
  const [index, setIndex] = useState(0);
  const [localBgmEnabled, setLocalBgmEnabled] = useState(() => loadAudioPreferences().bgmEnabled);
  const [mood, setMood] = useState<'idle' | 'happy' | 'cheer' | 'thinking'>('cheer');
  const [banner, setBanner] = useState('');
  const [inDiscovery, setInDiscovery] = useState(() =>
    shouldStartInDiscovery(session.mode, Boolean(session.questions[0]?.discovery)),
  );
  const [discoveryDoneForQ, setDiscoveryDoneForQ] = useState(false);
  const [missesOnCurrent, setMissesOnCurrent] = useState(0);
  const [isTransitioning, setIsTransitioning] = useState(false);
  const [stonesEarned, setStonesEarned] = useState(0);
  const [dailyPracticeEarned, setDailyPracticeEarned] = useState(dailyPracticeStonesEarned);
  const [practiceCapped, setPracticeCapped] = useState(
    session.mode === 'practice' && dailyPracticeStonesEarned >= dailyPracticeStonesLimit,
  );
  const [milestoneAwards, setMilestoneAwards] = useState<MilestoneAward[]>([]);
  const [unlockedLetters, setUnlockedLetters] = useState<string[]>([]);
  const [retreated, setRetreated] = useState(false);
  const [completed, setCompleted] = useState(false);
  const [hwSubmitting, setHwSubmitting] = useState(false);
  const [hwFeedback, setHwFeedback] = useState('');
  const questionStartRef = useRef<number>(Date.now());
  const transitionTimerRef = useRef<number | null>(null);

  const currentQ = session.questions[index];
  const effectiveBgmEnabled = bgmEnabled ?? localBgmEnabled;

  const handleToggleBgm = () => {
    playSparkleChime('tap');
    if (onToggleBgm) {
      onToggleBgm();
      return;
    }
    const next = updateAudioPreferences({ bgmEnabled: !effectiveBgmEnabled });
    setLocalBgmEnabled(next.bgmEnabled);
  };

  useEffect(() => {
    const unsub = subscribeAudioPreferences((prefs) => {
      setLocalBgmEnabled(prefs.bgmEnabled);
    });
    return () => {
      unsub();
      if (transitionTimerRef.current !== null) {
        window.clearTimeout(transitionTimerRef.current);
      }
      stopSpeaking();
    };
  }, []);

  useEffect(() => {
    const silentReadingNow = Boolean(
      currentQ && !completed && !retreated && !inDiscovery && isQuestionAudioDisabled(currentQ),
    );
    onQuestionAudioOffChange?.(silentReadingNow);
    return () => {
      onQuestionAudioOffChange?.(false);
    };
  }, [currentQ, completed, retreated, inDiscovery, onQuestionAudioOffChange]);

  useEffect(() => {
    if (!currentQ || completed || retreated || inDiscovery) return;
    questionStartRef.current = Date.now();
    setBanner('');
    setHwFeedback('');
    if (isQuestionAudioDisabled(currentQ)) {
      stopSpeaking();
    } else {
      void speakQuestion({
        text: currentQ.speak_text,
        lang: currentQ.speak_lang,
        sessionMode: session.mode,
      });
    }
    return () => stopSpeaking();
  }, [currentQ, completed, retreated, inDiscovery, session.mode]);

  const applyBatchResponse = (res: Awaited<ReturnType<typeof apiClient.submitAttemptBatch>>) => {
    if (res.total_stones_awarded > 0) {
      setStonesEarned((s) => s + res.total_stones_awarded);
    }
    if (typeof res.daily_practice_stones_earned === 'number') {
      setDailyPracticeEarned(res.daily_practice_stones_earned);
    }
    if (res.practice_stones_capped) {
      setPracticeCapped(true);
    }
    if (res.milestone_awards && res.milestone_awards.length > 0) {
      setMilestoneAwards((prev) => mergeUniqueMilestones(prev, res.milestone_awards));
    }
    if (res.unlocked_letter_ids.length > 0) {
      setUnlockedLetters(res.unlocked_letter_ids);
    }
  };

  const sendAttemptAsync = (attempt: AttemptInput) => {
    void enqueueAttempt(attempt).then(() =>
      flushAttemptQueue(async (batch) => {
        const res = await apiClient.submitAttemptBatch(batch);
        applyBatchResponse(res);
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
      setInDiscovery(
        shouldStartInDiscovery(session.mode, Boolean(session.questions[nextIdx]?.discovery)),
      );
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

  const applyMissOutcome = (
    hasDiscovery: boolean,
    discoveryMessage: string,
    retryMessage?: string,
  ) => {
    playSparkleChime('gentle');
    setMood('thinking');
    const outcome = evaluateMissOutcome(missesOnCurrent, hasDiscovery);
    setMissesOnCurrent(outcome.nextMisses);
    if (outcome.shouldRetreat) {
      setBanner('🌟 きょうは ここまで よく がんばったね！あしたの リベンジに しよう！');
      setRetreated(true);
      return;
    }
    if (outcome.shouldEnterDiscovery) {
      setBanner(discoveryMessage);
      setInDiscovery(true);
      return;
    }
    if (retryMessage) {
      setBanner(retryMessage);
    }
  };

  const applyCorrectOptionBanner = (modeToSend: SessionMode) => {
    const localBonus = computeLocalStoneReward(modeToSend);
    if (modeToSend !== 'practice') {
      setBanner(`✨ やったね！きらきら せいかい！（💎+${localBonus}）`);
      return;
    }
    const remaining = Math.max(0, dailyPracticeStonesLimit - dailyPracticeEarned);
    const granted = Math.min(localBonus, remaining);
    setDailyPracticeEarned((prev) => Math.min(dailyPracticeStonesLimit, prev + granted));
    if (granted <= 0) {
      setPracticeCapped(true);
      setBanner('✨ やったね！きらきら せいかい！');
      return;
    }
    setBanner(`✨ やったね！きらきら せいかい！（💎+${granted}）`);
  };

  const handleOptionSelect = (optionId: string) => {
    if (!currentQ || inDiscovery || isTransitioning) return;
    const responseMs = Math.max(1, Date.now() - questionStartRef.current);

    if (isRapidTapBlocked(session.mode, responseMs)) {
      playSparkleChime('gentle');
      setMood('thinking');
      setBanner('⏳ じっくり みてから えらぼうね！');
      return;
    }

    const isCorrect = optionId === currentQ.answer_id;
    const modeToSend = resolveEffectiveAttemptMode(session.mode, discoveryDoneForQ);
    sendAttemptAsync({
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
    });

    if (isCorrect) {
      playSparkleChime('correct');
      setMood('happy');
      applyCorrectOptionBanner(modeToSend);
      scheduleNext(650);
      return;
    }

    applyMissOutcome(
      Boolean(currentQ.discovery),
      '🔍 おしい！ひみつの こうりゃく タイムで みつけよう！',
      isQuestionAudioDisabled(currentQ)
        ? '🌈 もういっかい じっくり みて チャレンジしてみよう！'
        : '🌈 もういっかい おとを きいて チャレンジしてみよう！',
    );
  };

  const handleHandwritingSubmit = async (strokes: StrokePoint[][], imageDataUrl: string) => {
    if (!currentQ || hwSubmitting || isTransitioning) return;
    setHwSubmitting(true);
    const responseMs = Math.max(500, Date.now() - questionStartRef.current);
    const guideMode = resolveHandwritingGuideMode(
      session.mode,
      discoveryDoneForQ,
      currentQ.handwriting_guide,
    );
    const modeToSend = resolveEffectiveAttemptMode(session.mode, discoveryDoneForQ);
    try {
      const evalRes = await apiClient.evaluateHandwriting({
        skill_id: currentQ.skill_id,
        target_char: currentQ.handwriting_char || '',
        guide_mode: guideMode,
        strokes,
        image_data_url: imageDataUrl,
      });
      setHwFeedback(evalRes.feedback);
      sendAttemptAsync({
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
        used_hint: didUseHandwritingHint(guideMode),
        discovery_completed: discoveryDoneForQ,
        handwriting_id: evalRes.handwriting_id,
        difficulty_tag: 'handwriting',
        answered_at: new Date().toISOString(),
      });

      if (evalRes.passed) {
        playSparkleChime('correct');
        setMood('happy');
        setBanner(`✨ ${evalRes.feedback}（${evalRes.score}てん）`);
        scheduleNext(700);
        return;
      }

      applyMissOutcome(
        Boolean(currentQ.discovery),
        '🔍 おしい！かたちの ちがいを ゆびで みつけてみよう！',
      );
    } catch {
      setHwFeedback('おっと！もういちど「できた！」をおしてみてね。');
    } finally {
      setHwSubmitting(false);
    }
  };

  if (retreated || completed) {
    return (
      <SessionFinishedCard
        bgGradient={palette.bgGradient}
        themeId={themeId}
        customMascotUrl={customMascotUrl}
        customMascotName={customMascotName}
        equippedAccessories={equippedAccessories}
        catalog={catalog}
        retreated={retreated}
        stonesEarned={stonesEarned}
        practiceCapped={practiceCapped}
        milestoneAwards={milestoneAwards}
        onDone={() => onFinish({ stonesEarned, retreated, unlockedLetters, milestoneAwards })}
      />
    );
  }

  if (!currentQ) {
    return (
      <EmptySessionCard bgGradient={palette.bgGradient} onExit={() => onExit(milestoneAwards)} />
    );
  }

  const defaultSpeech = discoveryDoneForQ
    ? '🔥 わかったね！もういちど チャレンジ！'
    : 'おうえんしてるよ！';
  const handwritingGuideMode = resolveHandwritingGuideMode(
    session.mode,
    discoveryDoneForQ,
    currentQ.handwriting_guide,
  );

  return (
    <div
      className={`fuwa-kid-noselect min-h-screen bg-gradient-to-br ${palette.bgGradient} p-4 sm:p-6 flex flex-col items-center`}
    >
      <div className="w-full max-w-2xl flex items-center justify-between gap-2 mb-4">
        <button
          type="button"
          onClick={() => onExit(milestoneAwards)}
          className="fuwa-btn px-4 py-2 rounded-full bg-white/90 text-slate-700 font-extrabold text-sm shadow cursor-pointer"
        >
          ← おへや
        </button>
        <div className="px-4 py-1.5 rounded-full bg-white/90 text-slate-800 font-extrabold text-xs sm:text-sm shadow">
          {getSessionModeLabel(session.mode)}
        </div>
        <div className="flex items-center gap-2">
          <button
            type="button"
            aria-pressed={effectiveBgmEnabled}
            aria-label={effectiveBgmEnabled ? 'BGMをオフにする' : 'BGMをオンにする'}
            onClick={handleToggleBgm}
            className={`fuwa-btn px-3 py-1.5 rounded-full font-extrabold text-xs sm:text-sm shadow cursor-pointer ${
              effectiveBgmEnabled ? 'bg-white/95 text-violet-600' : 'bg-slate-200/90 text-slate-500'
            }`}
          >
            {effectiveBgmEnabled ? '🎵 BGM' : '🔇 BGM'}
          </button>
          <div className="px-3.5 py-1.5 rounded-full bg-amber-400 text-white font-black text-sm shadow">
            {index + 1} / {session.questions.length}
          </div>
        </div>
      </div>

      <div className="w-full max-w-2xl h-3 rounded-full bg-white/70 overflow-hidden mb-5 shadow-inner">
        <div
          style={{ width: `${computeSessionProgressPct(index, session.questions.length)}%` }}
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
          speechBubble={banner || defaultSpeech}
        />
      </div>

      <AnimatePresence mode="wait">
        {inDiscovery && currentQ.discovery ? (
          <DiscoveryReview
            key={`disc-${currentQ.id}`}
            config={currentQ.discovery}
            difficultyTag={currentQ.difficulty_tag}
            sessionMode={session.mode}
            onComplete={() => {
              setInDiscovery(false);
              setDiscoveryDoneForQ(true);
              questionStartRef.current = Date.now();
              setBanner('🔥 さあ、ノーヒントで もういちど チャレンジ！');
            }}
          />
        ) : (
          <QuestionCard
            question={currentQ}
            index={index}
            sessionMode={session.mode}
            guideMode={handwritingGuideMode}
            hwSubmitting={hwSubmitting}
            hwFeedback={hwFeedback}
            isTransitioning={isTransitioning}
            onSelectOption={handleOptionSelect}
            onSubmitHandwriting={(strokes, dataUrl) =>
              void handleHandwritingSubmit(strokes, dataUrl)
            }
          />
        )}
      </AnimatePresence>
    </div>
  );
}
