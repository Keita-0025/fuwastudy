import { AnimatePresence, motion } from 'framer-motion';
import { useEffect, useRef, useState } from 'react';
import { playSparkleChime } from '../lib/audio';
import { THEME_PALETTES } from '../lib/themes';
import type { GachaItem, ThemeId } from '../types/api';

type MascotMood = 'idle' | 'happy' | 'cheer' | 'thinking';

interface MascotStageProps {
  themeId: ThemeId;
  customMascotUrl?: string | null;
  customMascotName?: string | null;
  equippedAccessories: string[];
  catalog: GachaItem[];
  mood?: MascotMood;
  speechBubble?: string;
  compact?: boolean;
}

const ACCESSORY_POSITIONS: Record<string, string> = {
  head: '-top-5 left-1/2 -translate-x-1/2 text-4xl',
  face: 'top-[38%] left-1/2 -translate-x-1/2 text-3xl',
  hand: 'bottom-4 -right-3 text-3xl',
  back: 'top-1/2 -left-5 -translate-y-1/2 text-3xl',
};

function getMascotMoodAnimation(mood: MascotMood) {
  if (mood === 'happy') {
    return {
      y: [0, -22, 0, -12, 0],
      scale: [1, 1.08, 0.96, 1.04, 1],
      rotate: [0, -4, 4, 0],
    };
  }
  if (mood === 'cheer') {
    return { y: [0, -10, 0], rotate: [-2, 2, -2] };
  }
  return { y: [0, -8, 0] };
}

export function MascotStage({
  themeId,
  customMascotUrl,
  customMascotName,
  equippedAccessories,
  catalog,
  mood = 'idle',
  speechBubble,
  compact = false,
}: MascotStageProps) {
  const palette = THEME_PALETTES[themeId];
  const [squishCount, setSquishCount] = useState(0);
  const [sparkles, setSparkles] = useState<number[]>([]);
  const timersRef = useRef<number[]>([]);

  useEffect(() => {
    return () => {
      for (const id of timersRef.current) {
        window.clearTimeout(id);
      }
      timersRef.current = [];
    };
  }, []);

  const imageSrc = customMascotUrl || palette.mascotImage;
  const displayName = customMascotName || palette.mascotName;

  const equippedItems = equippedAccessories
    .map((id) => catalog.find((item) => item.id === id))
    .filter((item): item is GachaItem => Boolean(item));

  const triggerSquish = () => {
    setSquishCount((c) => c + 1);
    playSparkleChime('tap');
    const id = Date.now();
    setSparkles((prev) => [...prev.slice(-4), id]);
    const tId = window.setTimeout(() => {
      setSparkles((prev) => prev.filter((x) => x !== id));
    }, 800);
    timersRef.current.push(tId);
  };

  const sizeClass = compact ? 'w-24 h-24 sm:w-28 sm:h-28' : 'w-44 h-44 sm:w-52 sm:h-52';

  return (
    <div
      className={`fuwa-kid-noselect relative flex flex-col items-center ${compact ? 'gap-1' : 'gap-2'}`}
    >
      {speechBubble && (
        <motion.div
          key={speechBubble}
          initial={{ opacity: 0, y: 6, scale: 0.94 }}
          animate={{ opacity: 1, y: 0, scale: 1 }}
          className="fuwa-glass rounded-2xl px-4 py-2 text-center text-sm sm:text-base font-bold text-slate-700 max-w-xs"
        >
          {speechBubble}
        </motion.div>
      )}

      <motion.button
        type="button"
        aria-label={`${displayName}をタップして応援`}
        onClick={triggerSquish}
        animate={getMascotMoodAnimation(mood)}
        transition={
          mood === 'happy'
            ? { duration: 0.75, type: 'spring', stiffness: 320, damping: 14 }
            : { duration: 2.8, repeat: Infinity, ease: 'easeInOut' }
        }
        whileTap={{ scaleX: 1.16, scaleY: 0.84 }}
        className="relative cursor-pointer focus:outline-none"
      >
        <motion.div
          key={squishCount}
          initial={squishCount > 0 ? { scaleX: 1.18, scaleY: 0.82 } : false}
          animate={{ scaleX: 1, scaleY: 1 }}
          transition={{ type: 'spring', stiffness: 450, damping: 12 }}
          className={`relative ${sizeClass} rounded-full p-1.5 bg-white/90 shadow-xl ring-4 ${palette.ring}`}
        >
          <img
            src={imageSrc}
            alt={displayName}
            className="w-full h-full object-cover rounded-full"
          />

          {equippedItems.map((item) => {
            const pos = ACCESSORY_POSITIONS[item.slot || 'head'] || ACCESSORY_POSITIONS.head;
            return (
              <motion.span
                key={item.id}
                aria-label={item.name}
                animate={{ rotate: [-5, 5, -5] }}
                transition={{ duration: 2.2, repeat: Infinity, ease: 'easeInOut' }}
                className={`pointer-events-none absolute drop-shadow-md ${pos} ${compact ? '!text-2xl' : ''}`}
              >
                {item.emoji}
              </motion.span>
            );
          })}

          <AnimatePresence>
            {(mood === 'happy' || sparkles.length > 0) && (
              <>
                <motion.span
                  initial={{ opacity: 0, scale: 0.4, x: -16, y: 0 }}
                  animate={{ opacity: 1, scale: 1.2, x: -34, y: -26 }}
                  exit={{ opacity: 0, scale: 0.3 }}
                  className="pointer-events-none absolute top-2 left-2 text-2xl"
                >
                  ✨
                </motion.span>
                <motion.span
                  initial={{ opacity: 0, scale: 0.4, x: 16, y: 0 }}
                  animate={{ opacity: 1, scale: 1.2, x: 34, y: -20 }}
                  exit={{ opacity: 0, scale: 0.3 }}
                  className="pointer-events-none absolute top-2 right-2 text-2xl"
                >
                  🌟
                </motion.span>
              </>
            )}
          </AnimatePresence>
        </motion.div>
      </motion.button>

      {!compact && (
        <span
          className={`px-3 py-0.5 rounded-full text-xs font-extrabold shadow-sm ${palette.badgeBg}`}
        >
          {displayName}
        </span>
      )}
    </div>
  );
}
