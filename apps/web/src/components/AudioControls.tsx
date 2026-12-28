import { speakQuestion } from '../lib/audio';
import type { SessionMode } from '../types/api';

interface AudioControlsProps {
  text: string;
  lang: 'ja-JP' | 'en-US';
  sessionMode?: SessionMode;
  disabled?: boolean;
}

export function AudioControls({ text, lang, sessionMode, disabled }: AudioControlsProps) {
  if (disabled) {
    return (
      <div className="inline-flex items-center gap-2 px-4 py-2 rounded-full bg-emerald-100 text-emerald-800 text-sm font-bold">
        <span>📖</span>
        <span>じぶんの めで よんでみよう！（おとオフ）</span>
      </div>
    );
  }

  return (
    <div className="flex flex-wrap items-center justify-center gap-3">
      <button
        type="button"
        onClick={() => void speakQuestion({ text, lang, sessionMode, rate: 1.0 })}
        className="fuwa-btn inline-flex items-center gap-2 px-5 py-3 rounded-full bg-gradient-to-r from-sky-400 to-blue-500 text-white font-extrabold text-base sm:text-lg shadow-lg cursor-pointer"
      >
        <span className="text-xl">🔊</span>
        <span>もういっかい</span>
      </button>
      <button
        type="button"
        onClick={() => void speakQuestion({ text, lang, sessionMode, rate: 0.75 })}
        className="fuwa-btn inline-flex items-center gap-2 px-5 py-3 rounded-full bg-gradient-to-r from-emerald-400 to-teal-500 text-white font-extrabold text-base sm:text-lg shadow-lg cursor-pointer"
      >
        <span className="text-xl">🐢</span>
        <span>ゆっくり</span>
      </button>
    </div>
  );
}
