import type { ThemeId } from '../types/api';

export interface ThemePalette {
  id: ThemeId;
  name: string;
  mascotName: string;
  mascotImage: string;
  bgGradient: string;
  roomWall: string;
  roomFloor: string;
  accent: string;
  accentSoft: string;
  badgeBg: string;
  ring: string;
  voicePitch: number;
}

export const THEME_PALETTES: Record<ThemeId, ThemePalette> = {
  sky: {
    id: 'sky',
    name: 'そらいろ',
    mascotName: 'ふわもこ',
    mascotImage: '/mascots/mascot-sky.jpg',
    bgGradient: 'from-sky-100 via-cyan-50 to-indigo-100',
    roomWall: 'from-sky-200/80 via-white/90 to-cyan-100/80',
    roomFloor: 'from-sky-100 to-indigo-100',
    accent: '#38bdf8',
    accentSoft: '#e0f2fe',
    badgeBg: 'bg-sky-500 text-white',
    ring: 'ring-sky-300',
    voicePitch: 1.25,
  },
  pink: {
    id: 'pink',
    name: 'いちごミルク',
    mascotName: 'マカロン',
    mascotImage: '/mascots/mascot-pink.jpg',
    bgGradient: 'from-pink-100 via-rose-50 to-amber-50',
    roomWall: 'from-pink-200/80 via-white/90 to-rose-100/80',
    roomFloor: 'from-rose-100 to-pink-100',
    accent: '#fb7185',
    accentSoft: '#ffe4e6',
    badgeBg: 'bg-pink-500 text-white',
    ring: 'ring-pink-300',
    voicePitch: 1.32,
  },
  lavender: {
    id: 'lavender',
    name: 'こあくま',
    mascotName: 'ラベンダー',
    mascotImage: '/mascots/mascot-lavender.jpg',
    bgGradient: 'from-purple-100 via-fuchsia-50 to-indigo-100',
    roomWall: 'from-purple-200/80 via-white/90 to-fuchsia-100/80',
    roomFloor: 'from-purple-100 to-fuchsia-100',
    accent: '#a855f7',
    accentSoft: '#f3e8ff',
    badgeBg: 'bg-purple-500 text-white',
    ring: 'ring-purple-300',
    voicePitch: 1.15,
  },
};

export const THEME_LIST: ThemePalette[] = [
  THEME_PALETTES.sky,
  THEME_PALETTES.pink,
  THEME_PALETTES.lavender,
];
