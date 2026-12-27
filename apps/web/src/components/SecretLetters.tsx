import { motion } from 'framer-motion';
import { useState } from 'react';
import { playSparkleChime } from '../lib/audio';
import { THEME_PALETTES } from '../lib/themes';
import type { RewardState, SecretLetterView } from '../types/api';

interface SecretLettersProps {
  reward: RewardState;
  onMarkRead: (letterId: string) => Promise<void>;
  onBack: () => void;
}

function getLetterCardClass(letter: SecretLetterView): string {
  if (!letter.unlocked) {
    return 'bg-white/60 border-slate-200 opacity-75 cursor-not-allowed';
  }
  if (letter.rare_envelope) {
    return 'bg-gradient-to-br from-amber-100 to-yellow-50 border-amber-400 shadow-md cursor-pointer';
  }
  return 'bg-white border-pink-200 shadow-md cursor-pointer';
}

function getLetterIcon(letter: SecretLetterView): string {
  if (!letter.unlocked) {
    return '🔒';
  }
  return letter.rare_envelope ? '✨💌' : '💌';
}

export function SecretLetters({ reward, onMarkRead, onBack }: SecretLettersProps) {
  const palette = THEME_PALETTES[reward.theme_id];
  const [opened, setOpened] = useState<SecretLetterView | null>(null);
  const unlockedCount = reward.letters.filter((l) => l.unlocked).length;

  const openLetter = (letter: SecretLetterView) => {
    if (!letter.unlocked) return;
    setOpened(letter);
    playSparkleChime(letter.rare_envelope ? 'fanfare' : 'correct');
    if (!letter.read) {
      void onMarkRead(letter.id);
    }
  };

  return (
    <div className={`min-h-screen bg-gradient-to-br ${palette.bgGradient} p-4 sm:p-6`}>
      <div className="max-w-4xl mx-auto flex flex-col gap-5">
        <div className="flex items-center justify-between">
          <button
            type="button"
            onClick={onBack}
            className="fuwa-btn px-4 py-2 rounded-full bg-white/95 font-black text-slate-700 shadow cursor-pointer"
          >
            ← おへやへ もどる
          </button>
          <div className="fuwa-glass px-4 py-1.5 rounded-full font-black text-purple-700 text-sm">
            💌 あいた てがみ：{unlockedCount} / {reward.letters.length} つう
          </div>
        </div>

        <div className="fuwa-glass rounded-3xl p-5 text-center">
          <h2 className="text-2xl font-black text-slate-800">💌 ひみつの てがみ ポスト</h2>
          <p className="text-sm font-bold text-slate-600 mt-1">
            おぼえた ひらがな だけで よめる てがみが じどうで とどくよ！たまに パパ・ママの きんいろ
            レアふうとうも…！
          </p>
        </div>

        {opened && (
          <motion.div
            initial={{ opacity: 0, y: 10 }}
            animate={{ opacity: 1, y: 0 }}
            className={`rounded-3xl p-6 border-4 shadow-2xl ${
              opened.rare_envelope
                ? 'bg-gradient-to-br from-amber-50 via-yellow-50 to-rose-50 border-amber-400'
                : 'bg-white border-pink-300'
            }`}
          >
            <div className="flex items-center justify-between mb-3">
              <span className="px-3 py-1 rounded-full bg-pink-100 text-pink-800 font-black text-xs">
                {opened.rare_envelope ? '✨ レアふうとう' : '💌 おともだちから'} ・{' '}
                {opened.sender_name} より
              </span>
              <button
                type="button"
                onClick={() => setOpened(null)}
                className="text-sm font-black text-slate-500 cursor-pointer"
              >
                とじる
              </button>
            </div>
            <h3 className="text-xl font-black text-slate-800 mb-3">{opened.title}</h3>
            <p className="text-2xl sm:text-3xl font-black text-slate-800 leading-relaxed tracking-wide bg-white/80 rounded-2xl p-5 border border-pink-100">
              {opened.body}
            </p>
          </motion.div>
        )}

        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
          {reward.letters.map((letter) => (
            <button
              key={letter.id}
              type="button"
              disabled={!letter.unlocked}
              onClick={() => openLetter(letter)}
              className={`fuwa-btn rounded-2xl p-4 text-left border-2 transition-all ${getLetterCardClass(letter)}`}
            >
              <div className="flex items-center justify-between mb-1">
                <span className="text-2xl">{getLetterIcon(letter)}</span>
                <span className="text-xs font-black text-slate-500">{letter.sender_name}</span>
              </div>
              <div className="font-black text-slate-800 text-sm">{letter.title}</div>
              {letter.unlocked ? (
                <div className="mt-2 text-xs font-extrabold text-pink-600">
                  {letter.read ? 'よんだよ ✓' : 'あたらしい てがみ！ タップして よむ'}
                </div>
              ) : (
                <div className="mt-2 text-[11px] font-bold text-slate-500">
                  ひつような もじ：{letter.required_chars.join(' ')}
                </div>
              )}
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}
