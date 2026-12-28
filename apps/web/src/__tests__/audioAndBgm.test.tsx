import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { HomeRoom } from '../components/HomeRoom';
import { ParentSettingsTab } from '../components/ParentSettingsTab';
import { PlaySession } from '../components/PlaySession';
import { VOICEVOX_CREDIT, VOICE_PREVIEW_TEXT_JA, computeAudioClipKey } from '../domain/audioVoice';
import { getBgmScore } from '../domain/bgmScore';
import {
  installAudioUnlock,
  preloadAudioManifest,
  resetAudioManifestCache,
  speakQuestion,
  stopSpeaking,
} from '../lib/audio';
import { loadAudioPreferences, updateAudioPreferences } from '../lib/audioPreferences';
import { getBgmCurrentGain, installBgmLifecycle, isBgmPlaying, syncBgmState } from '../lib/bgm';
import type { CurriculumTree, PlaySession as PlaySessionData, RewardState } from '../types/api';

describe('Manifest-driven voice resolution, zero-404 fallback, and natural pitch=1.0', () => {
  const originalFetch = globalThis.fetch;
  const originalAudio = globalThis.Audio;
  const originalSpeech = window.speechSynthesis;
  const originalUtterance = globalThis.SpeechSynthesisUtterance;

  beforeEach(() => {
    localStorage.clear();
    resetAudioManifestCache();
  });

  afterEach(() => {
    stopSpeaking();
    resetAudioManifestCache();
    globalThis.fetch = originalFetch;
    globalThis.Audio = originalAudio;
    Object.defineProperty(window, 'speechSynthesis', {
      configurable: true,
      writable: true,
      value: originalSpeech,
    });
    globalThis.SpeechSynthesisUtterance = originalUtterance;
    vi.restoreAllMocks();
  });

  function installMockSpeech() {
    const spoken: Array<{ text: string; lang: string; rate: number; pitch: number }> = [];
    class MockUtterance {
      text: string;
      lang = '';
      rate = 1;
      pitch = 1;
      volume = 1;
      voice: SpeechSynthesisVoice | null = null;
      onend: (() => void) | null = null;
      onerror: (() => void) | null = null;
      constructor(text: string) {
        this.text = text;
      }
    }
    const mockSpeech = {
      speaking: false,
      paused: false,
      getVoices: () => [{ lang: 'ja-JP', name: 'Kyoko' }],
      cancel: vi.fn(),
      resume: vi.fn(),
      speak: vi.fn((u: MockUtterance) => {
        spoken.push({ text: u.text, lang: u.lang, rate: u.rate, pitch: u.pitch });
      }),
    };
    Object.defineProperty(window, 'speechSynthesis', {
      configurable: true,
      writable: true,
      value: mockSpeech,
    });
    globalThis.SpeechSynthesisUtterance =
      MockUtterance as unknown as typeof SpeechSynthesisUtterance;
    return { spoken, mockSpeech };
  }

  it('skips Audio HTTP requests on manifest miss and falls back immediately with pitch=1.0', async () => {
    const { spoken } = installMockSpeech();
    const audioCtorSpy = vi.fn();
    globalThis.Audio = audioCtorSpy as unknown as typeof Audio;
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({ version: 1, clips: {} }),
    }) as unknown as typeof fetch;

    await preloadAudioManifest();
    await speakQuestion({
      text: 'あ！ あり の 「あ」 は どれかな？',
      lang: 'ja-JP',
      sessionMode: 'practice',
    });

    expect(audioCtorSpy).not.toHaveBeenCalled();
    expect(spoken).toHaveLength(1);
    expect(spoken[0]?.pitch).toBe(1.0);
    expect(spoken[0]?.text).toBe('あ！ありの「あ」はどれかな？');
  });

  it('plays manifest clip for selected voice in practice and switches to clear voice in boss modes', async () => {
    const { spoken } = installMockSpeech();
    const loadedUrls: string[] = [];

    class ImmediateAudio {
      playbackRate = 1;
      oncanplaythrough: (() => void) | null = null;
      onerror: (() => void) | null = null;
      onended: (() => void) | null = null;
      pause = vi.fn();
      play = vi.fn().mockResolvedValue(undefined);
      constructor(url: string) {
        loadedUrls.push(url);
      }
      load() {
        queueMicrotask(() => this.oncanplaythrough?.());
      }
    }
    globalThis.Audio = ImmediateAudio as unknown as typeof Audio;

    const jaKey = computeAudioClipKey('ja-JP', 'あ！ありの「あ」はどれかな？');
    const enKey = computeAudioClipKey('en-US', 'A! Apple starts with A!');
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        version: 1,
        clips: {
          tsumugi: [jaKey],
          woman_clear: [jaKey],
          en_leda: [enKey],
          en_clear: [enKey],
        },
      }),
    }) as unknown as typeof fetch;

    updateAudioPreferences({ jaVoice: 'tsumugi', bossClearVoice: true });
    await preloadAudioManifest();

    await speakQuestion({
      text: 'あ！ ありの 「あ」 は どれかな？',
      lang: 'ja-JP',
      sessionMode: 'practice',
    });
    expect(loadedUrls[0]).toBe(`/content/audio/tsumugi/${jaKey}.mp3`);

    await speakQuestion({
      text: 'あ！ ありの 「あ」 は どれかな？',
      lang: 'ja-JP',
      sessionMode: 'crown_test',
    });
    expect(loadedUrls[1]).toBe(`/content/audio/woman_clear/${jaKey}.mp3`);

    await speakQuestion({
      text: 'A! Apple starts with A!',
      lang: 'en-US',
      sessionMode: 'practice',
    });
    expect(loadedUrls[2]).toBe(`/content/audio/en_leda/${enKey}.mp3`);

    await speakQuestion({
      text: 'A! Apple starts with A!',
      lang: 'en-US',
      sessionMode: 'revenge',
    });
    expect(loadedUrls[3]).toBe(`/content/audio/en_clear/${enKey}.mp3`);

    updateAudioPreferences({ bossClearVoice: false });
    await speakQuestion({
      text: 'あ！ありの「あ」はどれかな？',
      lang: 'ja-JP',
      sessionMode: 'surprise_mastery',
    });
    expect(loadedUrls[4]).toBe(`/content/audio/tsumugi/${jaKey}.mp3`);
    expect(spoken).toHaveLength(0);
  });

  it('retries after transient autoplay block and falls back to secondary voice on permanent clip error', async () => {
    const { spoken } = installMockSpeech();
    const attemptedUrls: string[] = [];
    let failMode: 'transient' | 'permanent_hau' | 'ok' = 'transient';

    class ControlledAudio {
      playbackRate = 1;
      oncanplaythrough: (() => void) | null = null;
      onerror: (() => void) | null = null;
      onended: (() => void) | null = null;
      onpause: (() => void) | null = null;
      pause = vi.fn();
      private url: string;
      constructor(url: string) {
        this.url = url;
        attemptedUrls.push(url);
      }
      play = vi.fn(() => {
        if (failMode === 'transient') {
          return Promise.reject(new Error('NotAllowedError'));
        }
        return Promise.resolve();
      });
      load() {
        queueMicrotask(() => {
          if (failMode === 'permanent_hau' && this.url.includes('/hau/')) {
            this.onerror?.();
            return;
          }
          this.oncanplaythrough?.();
        });
      }
    }
    globalThis.Audio = ControlledAudio as unknown as typeof Audio;

    const jaKey = computeAudioClipKey('ja-JP', 'すごいよ！せいかい！');
    globalThis.fetch = vi.fn().mockResolvedValue({
      ok: true,
      json: async () => ({
        version: 1,
        clips: {
          hau: [jaKey],
          woman_clear: [jaKey],
        },
      }),
    }) as unknown as typeof fetch;

    updateAudioPreferences({ jaVoice: 'hau', bossClearVoice: true });
    await preloadAudioManifest();

    await speakQuestion({
      text: 'すごいよ！せいかい！',
      lang: 'ja-JP',
      sessionMode: 'practice',
    });
    expect(attemptedUrls[0]).toBe(`/content/audio/hau/${jaKey}.mp3`);
    expect(spoken).toHaveLength(1);

    failMode = 'ok';
    await speakQuestion({
      text: 'すごいよ！せいかい！',
      lang: 'ja-JP',
      sessionMode: 'practice',
    });
    expect(attemptedUrls[1]).toBe(`/content/audio/hau/${jaKey}.mp3`);
    expect(spoken).toHaveLength(1);

    failMode = 'permanent_hau';
    await speakQuestion({
      text: 'すごいよ！せいかい！',
      lang: 'ja-JP',
      sessionMode: 'practice',
    });
    expect(attemptedUrls[2]).toBe(`/content/audio/hau/${jaKey}.mp3`);
    expect(attemptedUrls[3]).toBe(`/content/audio/woman_clear/${jaKey}.mp3`);
    expect(spoken).toHaveLength(1);
  });
});

describe('Procedural Web Audio BGM lifecycle, ducking, and auto-pause', () => {
  const originalAudioContext = window.AudioContext;
  const originalSpeech = window.speechSynthesis;
  const originalUtterance = globalThis.SpeechSynthesisUtterance;

  afterEach(() => {
    stopSpeaking();
    syncBgmState({ enabled: false, scene: null, audioOff: false });
    Object.defineProperty(window, 'AudioContext', {
      configurable: true,
      writable: true,
      value: originalAudioContext,
    });
    Object.defineProperty(window, 'speechSynthesis', {
      configurable: true,
      writable: true,
      value: originalSpeech,
    });
    globalThis.SpeechSynthesisUtterance = originalUtterance;
    Object.defineProperty(document, 'hidden', { configurable: true, value: false });
    vi.restoreAllMocks();
  });

  it('starts after unlock, ducks during speech, pauses on audio_off and hidden tab', async () => {
    let ctxState = 'suspended';
    const oscStarts = vi.fn();

    class MockBgmAudioContext {
      currentTime = 1.0;
      destination = {};
      get state() {
        return ctxState;
      }
      resume = vi.fn().mockImplementation(() => {
        ctxState = 'running';
        return Promise.resolve();
      });
      createBuffer = vi.fn().mockReturnValue({ length: 1 });
      createBufferSource = vi.fn().mockReturnValue({
        buffer: null,
        connect: vi.fn(),
        start: vi.fn(),
      });
      createGain = vi.fn().mockImplementation(() => ({
        gain: {
          value: 0,
          setValueAtTime: vi.fn(),
          linearRampToValueAtTime: vi.fn(),
          exponentialRampToValueAtTime: vi.fn(),
          setTargetAtTime: vi.fn(),
        },
        connect: vi.fn(),
        disconnect: vi.fn(),
      }));
      createOscillator = vi.fn().mockImplementation(() => ({
        type: 'sine',
        frequency: { setValueAtTime: vi.fn() },
        connect: vi.fn(),
        start: oscStarts,
        stop: vi.fn(),
      }));
    }

    const utteranceRef: { current: { onend: (() => void) | null } | null } = { current: null };
    class MockUtterance {
      text: string;
      lang = '';
      rate = 1;
      pitch = 1;
      volume = 1;
      voice: SpeechSynthesisVoice | null = null;
      onend: (() => void) | null = null;
      onerror: (() => void) | null = null;
      constructor(text: string) {
        this.text = text;
      }
    }

    Object.defineProperty(window, 'AudioContext', {
      configurable: true,
      writable: true,
      value: MockBgmAudioContext,
    });
    Object.defineProperty(window, 'speechSynthesis', {
      configurable: true,
      writable: true,
      value: {
        speaking: false,
        paused: false,
        getVoices: () => [],
        cancel: vi.fn(),
        resume: vi.fn(),
        speak: vi.fn((u: MockUtterance) => {
          utteranceRef.current = u;
        }),
      },
    });
    globalThis.SpeechSynthesisUtterance =
      MockUtterance as unknown as typeof SpeechSynthesisUtterance;

    const cleanupUnlock = installAudioUnlock();
    const cleanupBgm = installBgmLifecycle();

    syncBgmState({ enabled: true, scene: 'home', audioOff: false });
    expect(isBgmPlaying()).toBe(false);

    window.dispatchEvent(new Event('pointerdown'));
    await Promise.resolve();
    expect(isBgmPlaying()).toBe(true);
    expect(oscStarts).toHaveBeenCalled();

    const homeScore = getBgmScore('home');
    expect(getBgmCurrentGain()).toBeCloseTo(homeScore.baseGain, 5);

    await speakQuestion({ text: 'こんにちは', lang: 'ja-JP' });
    expect(getBgmCurrentGain()).toBeCloseTo(homeScore.baseGain * homeScore.duckedGainRatio, 5);

    utteranceRef.current?.onend?.();
    expect(getBgmCurrentGain()).toBeCloseTo(homeScore.baseGain, 5);

    syncBgmState({ enabled: true, scene: 'practice', audioOff: true });
    expect(isBgmPlaying()).toBe(false);

    syncBgmState({ enabled: true, scene: 'boss', audioOff: false });
    expect(isBgmPlaying()).toBe(true);

    Object.defineProperty(document, 'hidden', { configurable: true, value: true });
    document.dispatchEvent(new Event('visibilitychange'));
    expect(isBgmPlaying()).toBe(false);

    cleanupBgm();
    cleanupUnlock();
  });
});

describe('Voice selection, BGM toggle, and credit UI across HomeRoom, PlaySession, and ParentSettingsTab', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
    cleanup();
    stopSpeaking();
    vi.restoreAllMocks();
  });

  const sampleReward: RewardState = {
    stones: 100,
    shards: 0,
    gacha_tickets: 1,
    pity_counter: 0,
    login_streak: 3,
    total_login_days: 5,
    max_login_streak: 3,
    claimed_today: true,
    claimed_login_milestones: [],
    claimed_learning_milestones: [],
    learning_milestones: [],
    daily_practice_stones_earned: 0,
    daily_practice_stones_limit: 15,
    theme_id: 'sky',
    equipped_accessories: [],
    room_furniture: [],
    owned_item_ids: [],
    catalog: [],
    sticker_placements: [],
    letters: [],
    real_tickets: [],
  };

  const sampleTree: CurriculumTree = {
    subjects: [],
    units: [],
    skills: [],
    intro_gear_active: false,
  };

  it('HomeRoom lets children switch voices, preview speech, toggle BGM, and shows VOICEVOX credit', () => {
    render(
      <HomeRoom
        childName="ひまり"
        reward={sampleReward}
        tree={sampleTree}
        onSelectTheme={vi.fn()}
        onClaimLoginBonus={vi.fn()}
        onStartSubject={vi.fn()}
        onOpenTab={vi.fn()}
        onOpenProfileSelector={vi.fn()}
      />,
    );

    expect(screen.getByText(VOICEVOX_CREDIT)).toBeTruthy();
    expect(
      screen.getByRole('button', { name: /やさしい おねえさん/ }).getAttribute('aria-pressed'),
    ).toBe('true');

    fireEvent.click(screen.getByRole('button', { name: /ずんだもん/ }));
    expect(loadAudioPreferences().jaVoice).toBe('zundamon');

    fireEvent.click(screen.getByRole('button', { name: /BGM ON/ }));
    expect(loadAudioPreferences().bgmEnabled).toBe(false);
    expect(screen.getByRole('button', { name: /BGM OFF/ })).toBeTruthy();
    expect(screen.getByRole('button', { name: /ためしぎき/ })).toBeTruthy();
    expect(VOICE_PREVIEW_TEXT_JA).toContain('せいかい');
  });

  it('PlaySession renders top-bar BGM toggle and notifies audio_off status', () => {
    const onAudioOffChange = vi.fn();
    const session: PlaySessionData = {
      session_id: 's_audio_ui',
      subject_id: 'reading',
      mode: 'practice',
      intro_gear_active: false,
      no_hint: false,
      questions: [
        {
          id: 'q_read_1',
          skill_id: 'read_1',
          subject_id: 'reading',
          layer: 2,
          format: 'sentence_picture',
          prompt: 'いぬ は ほね を もつ',
          speak_text: 'いぬ は ほね を もつ',
          speak_lang: 'ja-JP',
          audio_off: true,
          allow_audio_read: false,
          target_response_ms: 9000,
          options: [{ id: 'o1', label: 'いぬ', emoji: '🐶' }],
          answer_id: 'o1',
          role: 'new_encounter',
        },
      ],
    };

    render(
      <PlaySession
        session={session}
        themeId="sky"
        equippedAccessories={[]}
        catalog={[]}
        onQuestionAudioOffChange={onAudioOffChange}
        onFinish={vi.fn()}
        onExit={vi.fn()}
      />,
    );

    expect(onAudioOffChange).toHaveBeenCalledWith(true);
    const bgmBtn = screen.getByRole('button', { name: 'BGMをオフにする' });
    fireEvent.click(bgmBtn);
    expect(loadAudioPreferences().bgmEnabled).toBe(false);
  });

  it('ParentSettingsTab manages voice, bossClearVoice, BGM, and hides technical TTS jargon', () => {
    render(
      <ParentSettingsTab
        tickets={[]}
        newTicketTitle=""
        newTicketCrowns={5}
        assetKind="mascot"
        assetName=""
        localAssets={[]}
        onNewTicketTitleChange={vi.fn()}
        onNewTicketCrownsChange={vi.fn()}
        onAddTicket={vi.fn().mockResolvedValue(undefined)}
        onRemoveTicket={vi.fn().mockResolvedValue(undefined)}
        onAssetKindChange={vi.fn()}
        onAssetNameChange={vi.fn()}
        onUploadLocalAsset={vi.fn().mockResolvedValue(undefined)}
        onLocalAssetsChange={vi.fn()}
        onError={vi.fn()}
      />,
    );

    expect(screen.getByText('🔊 こえ・BGM せってい')).toBeTruthy();
    expect(screen.getByText(VOICEVOX_CREDIT)).toBeTruthy();
    expect(document.body.textContent).not.toContain('Google Cloud');
    expect(document.body.textContent).not.toContain('Neural2');

    fireEvent.click(screen.getByRole('button', { name: /しっかり おねえさん/ }));
    expect(loadAudioPreferences().jaVoice).toBe('metan');

    fireEvent.click(screen.getByRole('button', { name: 'ボスせん・テストの はっきり声' }));
    expect(loadAudioPreferences().bossClearVoice).toBe(false);

    fireEvent.click(screen.getByRole('button', { name: 'バックミュージック（BGM）' }));
    expect(loadAudioPreferences().bgmEnabled).toBe(false);
  });
});
