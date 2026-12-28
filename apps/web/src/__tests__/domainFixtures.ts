import type { AdventureUnitNode } from '../domain/adventureMap';
import type { CustomAssetRecord } from '../domain/customAssetRules';

export const SAMPLE_CUSTOM_ASSETS: {
  mascotA: CustomAssetRecord;
  sticker1: CustomAssetRecord;
  mascotB: CustomAssetRecord;
} = {
  mascotA: {
    id: 'm1',
    kind: 'mascot',
    name: 'A',
    dataUrl: 'data:image/png;base64,a',
    active: true,
    createdAt: '2026-01-01T00:00:00Z',
  },
  sticker1: {
    id: 's1',
    kind: 'sticker',
    name: 'S1',
    dataUrl: 'data:image/png;base64,s',
    active: false,
    createdAt: '2026-01-01T00:00:00Z',
  },
  mascotB: {
    id: 'm2',
    kind: 'mascot',
    name: 'B',
    dataUrl: 'data:image/png;base64,b',
    active: true,
    createdAt: '2026-01-02T00:00:00Z',
  },
};

export const SAMPLE_CHILD_PROFILES = [
  {
    id: 'c1',
    family_id: 'f1',
    name: 'ひまり',
    theme_id: 'sky' as const,
    started_at: '2026-12-01T00:00:00Z',
    created_at: '2026-12-01T00:00:00Z',
  },
  {
    id: 'c2',
    family_id: 'f1',
    name: 'そうた',
    theme_id: 'lavender' as const,
    started_at: '2026-12-02T00:00:00Z',
    created_at: '2026-12-02T00:00:00Z',
  },
];

export const ADVENTURE_UNIT_FIXTURES: {
  u1: AdventureUnitNode;
  u2: AdventureUnitNode;
  u3: AdventureUnitNode;
} = {
  u3: {
    id: 'math-u3',
    subject_id: 'math',
    title: 'ひきざん',
    order: 3,
    crown_test_ready: false,
    unlocked: false,
    boss_cleared: false,
    cleared_count: 0,
    mastered_count: 0,
    total_count: 4,
    stage_status: 'locked',
  },
  u1: {
    id: 'math-u1',
    subject_id: 'math',
    title: '10までのかず',
    order: 1,
    crown_test_ready: true,
    unlocked: true,
    boss_cleared: true,
    cleared_count: 5,
    mastered_count: 5,
    total_count: 5,
    stage_status: 'mastered',
  },
  u2: {
    id: 'math-u2',
    subject_id: 'math',
    title: 'たしざん',
    order: 2,
    crown_test_ready: true,
    unlocked: true,
    boss_cleared: false,
    cleared_count: 3,
    mastered_count: 0,
    total_count: 5,
    stage_status: 'boss_ready',
  },
};

export const AUDIO_CLIP_SHARED_VECTORS: Array<{
  lang: 'ja-JP' | 'en-US';
  text: string;
  wantNorm: string;
  wantKey: string;
}> = [
  {
    lang: 'ja-JP',
    text: 'あ！ありの「あ」はどれかな？',
    wantNorm: 'あ！ありの「あ」はどれかな？',
    wantKey: '7c17ae7f876906d0',
  },
  {
    lang: 'ja-JP',
    text: '  あ！ あり　の 「あ」 は\tどれ かな？ \n',
    wantNorm: 'あ！ありの「あ」はどれかな？',
    wantKey: '7c17ae7f876906d0',
  },
  {
    lang: 'ja-JP',
    text: 'すごいよ！せいかい！',
    wantNorm: 'すごいよ！せいかい！',
    wantKey: '932907eddd917315',
  },
  {
    lang: 'ja-JP',
    text: 'あ！ありの「あ」はどれかな？ すごいよ！せいかい！',
    wantNorm: 'あ！ありの「あ」はどれかな？すごいよ！せいかい！',
    wantKey: 'c3ecfe26f5ac3cc2',
  },
  {
    lang: 'en-US',
    text: '  A!  Apple\tstarts　with  A!  ',
    wantNorm: 'A! Apple starts with A!',
    wantKey: '72fc3fc2e71a8e67',
  },
  {
    lang: 'en-US',
    text: 'Awesome! Great job!',
    wantNorm: 'Awesome! Great job!',
    wantKey: 'c2836d071d41c026',
  },
  {
    lang: 'ja-JP',
    text: '  \t\n　 ',
    wantNorm: '',
    wantKey: '',
  },
];
