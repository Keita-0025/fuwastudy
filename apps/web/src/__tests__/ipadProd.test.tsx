import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { HandwritingCanvas } from '../components/HandwritingCanvas';
import { ParentLineSettings } from '../components/ParentLineSettings';
import { ParentSettingsTab } from '../components/ParentSettingsTab';
import { MAX_LOCAL_ASSET_EDGE_PX, computeResizedDimensions } from '../domain/customAssetRules';
import { installAudioUnlock, speakQuestion, stopSpeaking } from '../lib/audio';
import { compressLocalAssetFile, saveLocalCustomAsset } from '../lib/customAssets';
import type { LineReportPreviewResponse } from '../types/api';

describe('computeResizedDimensions pure domain boundaries', () => {
  it('keeps dimensions within 512px and scales larger images preserving aspect ratio', () => {
    expect(computeResizedDimensions(400, 300)).toEqual({ width: 400, height: 300 });
    expect(computeResizedDimensions(MAX_LOCAL_ASSET_EDGE_PX, MAX_LOCAL_ASSET_EDGE_PX)).toEqual({
      width: 512,
      height: 512,
    });
    expect(computeResizedDimensions(1024, 512)).toEqual({ width: 512, height: 256 });
    expect(computeResizedDimensions(600, 1200)).toEqual({ width: 256, height: 512 });
    expect(computeResizedDimensions(10, 5000)).toEqual({ width: 1, height: 512 });
    expect(computeResizedDimensions(0, 100)).toEqual({ width: 0, height: 0 });
  });
});

describe('iPad Safari audio unlock, interrupted recovery, and speech cancellation guard', () => {
  const originalAudioContext = window.AudioContext;
  const originalSpeechSynthesis = window.speechSynthesis;
  const originalUtterance = globalThis.SpeechSynthesisUtterance;
  const originalAudio = globalThis.Audio;

  afterEach(() => {
    Object.defineProperty(window, 'AudioContext', {
      configurable: true,
      writable: true,
      value: originalAudioContext,
    });
    Object.defineProperty(window, 'speechSynthesis', {
      configurable: true,
      writable: true,
      value: originalSpeechSynthesis,
    });
    globalThis.SpeechSynthesisUtterance = originalUtterance;
    globalThis.Audio = originalAudio;
  });

  it('unlocks suspended/interrupted AudioContext, warms speech voices, and re-arms on visibilitychange', () => {
    let ctxState = 'suspended';
    const resume = vi.fn().mockImplementation(() => {
      ctxState = 'running';
      return Promise.resolve();
    });
    const start = vi.fn();
    const connect = vi.fn();
    const createBuffer = vi.fn().mockReturnValue({ length: 1 });
    const createBufferSource = vi.fn().mockReturnValue({
      buffer: null,
      connect,
      start,
    });
    class MockAudioContext {
      get state() {
        return ctxState;
      }
      destination = {};
      resume = resume;
      createBuffer = createBuffer;
      createBufferSource = createBufferSource;
    }

    const listeners = new Map<string, Set<EventListener>>();
    const getVoices = vi.fn().mockReturnValue([{ lang: 'ja-JP', name: 'Kyoko' }]);
    const speak = vi.fn();
    const mockSpeech = {
      speaking: false,
      paused: false,
      getVoices,
      cancel: vi.fn(),
      resume: vi.fn(),
      speak,
      addEventListener: vi.fn((type: string, fn: EventListener) => {
        const set = listeners.get(type) ?? new Set<EventListener>();
        set.add(fn);
        listeners.set(type, set);
      }),
      removeEventListener: vi.fn((type: string, fn: EventListener) => {
        listeners.get(type)?.delete(fn);
      }),
    };

    class MockUtterance {
      text: string;
      volume = 1;
      lang = '';
      rate = 1;
      pitch = 1;
      voice: SpeechSynthesisVoice | null = null;
      constructor(text: string) {
        this.text = text;
      }
    }

    Object.defineProperty(window, 'AudioContext', {
      configurable: true,
      writable: true,
      value: MockAudioContext,
    });
    Object.defineProperty(window, 'speechSynthesis', {
      configurable: true,
      writable: true,
      value: mockSpeech,
    });
    globalThis.SpeechSynthesisUtterance =
      MockUtterance as unknown as typeof SpeechSynthesisUtterance;

    const cleanup = installAudioUnlock();
    expect(getVoices).toHaveBeenCalledTimes(1);

    window.dispatchEvent(new Event('pointerdown'));
    expect(resume).toHaveBeenCalledTimes(1);
    expect(createBuffer).toHaveBeenCalledWith(1, 1, 22050);
    expect(connect).toHaveBeenCalledTimes(1);
    expect(start).toHaveBeenCalledWith(0);
    expect(speak).toHaveBeenCalledTimes(1);

    window.dispatchEvent(new Event('touchstart'));
    expect(resume).toHaveBeenCalledTimes(1);

    ctxState = 'interrupted';
    document.dispatchEvent(new Event('visibilitychange'));
    window.dispatchEvent(new Event('touchend'));
    expect(resume).toHaveBeenCalledTimes(2);

    for (const fn of listeners.get('voiceschanged') ?? []) {
      fn(new Event('voiceschanged'));
    }
    expect(getVoices.mock.calls.length).toBeGreaterThanOrEqual(3);

    cleanup();
    expect(mockSpeech.removeEventListener).toHaveBeenCalledWith(
      'voiceschanged',
      expect.any(Function),
    );
  });

  it('does not speak cancelled question after stopSpeaking interrupts audioUrl preload', async () => {
    const speak = vi.fn();
    Object.defineProperty(window, 'speechSynthesis', {
      configurable: true,
      writable: true,
      value: {
        speaking: false,
        paused: false,
        getVoices: () => [],
        cancel: vi.fn(),
        resume: vi.fn(),
        speak,
      },
    });
    class MockUtterance {
      text: string;
      lang = '';
      rate = 1;
      pitch = 1;
      constructor(text: string) {
        this.text = text;
      }
    }
    globalThis.SpeechSynthesisUtterance =
      MockUtterance as unknown as typeof SpeechSynthesisUtterance;

    class PendingAudio {
      playbackRate = 1;
      oncanplaythrough: (() => void) | null = null;
      onerror: (() => void) | null = null;
      pause = vi.fn();
      load = vi.fn();
      play = vi.fn().mockResolvedValue(undefined);
    }
    globalThis.Audio = PendingAudio as unknown as typeof Audio;

    const pendingSpeak = speakQuestion({
      text: 'キャンセルされる問題',
      lang: 'ja-JP',
      audioUrl: '/content/audio/missing-cancel-test.wav',
    });
    stopSpeaking();
    await pendingSpeak;

    expect(speak).not.toHaveBeenCalled();
  });

  it('prevents delayed oncanplaythrough from playing after 1200ms timeout while preserving normal playback', async () => {
    vi.useFakeTimers();
    try {
      const speak = vi.fn();
      Object.defineProperty(window, 'speechSynthesis', {
        configurable: true,
        writable: true,
        value: {
          speaking: false,
          paused: false,
          getVoices: () => [],
          cancel: vi.fn(),
          resume: vi.fn(),
          speak,
        },
      });
      class MockUtterance {
        text: string;
        lang = '';
        rate = 1;
        pitch = 1;
        constructor(text: string) {
          this.text = text;
        }
      }
      globalThis.SpeechSynthesisUtterance =
        MockUtterance as unknown as typeof SpeechSynthesisUtterance;

      const instances: Array<{
        play: ReturnType<typeof vi.fn>;
        pause: ReturnType<typeof vi.fn>;
        capturedCanPlayThrough: (() => void) | null;
        currentCanPlayThrough: (() => void) | null;
        currentOnError: (() => void) | null;
      }> = [];

      class TrackedAudio {
        playbackRate = 1;
        play = vi.fn().mockResolvedValue(undefined);
        pause = vi.fn();
        load = vi.fn();
        private _oncanplaythrough: (() => void) | null = null;
        private _onerror: (() => void) | null = null;
        private record: (typeof instances)[number];

        constructor() {
          this.record = {
            play: this.play,
            pause: this.pause,
            capturedCanPlayThrough: null,
            currentCanPlayThrough: null,
            currentOnError: null,
          };
          instances.push(this.record);
        }

        get oncanplaythrough() {
          return this._oncanplaythrough;
        }

        set oncanplaythrough(fn: (() => void) | null) {
          this._oncanplaythrough = fn;
          this.record.currentCanPlayThrough = fn;
          if (fn) {
            this.record.capturedCanPlayThrough = fn;
          }
        }

        get onerror() {
          return this._onerror;
        }

        set onerror(fn: (() => void) | null) {
          this._onerror = fn;
          this.record.currentOnError = fn;
        }
      }
      globalThis.Audio = TrackedAudio as unknown as typeof Audio;

      const slowSpeak = speakQuestion({
        text: 'タイムアウト問題',
        lang: 'ja-JP',
        audioUrl: '/content/audio/slow-timeout-regression.wav',
      });
      await vi.advanceTimersByTimeAsync(1200);
      await slowSpeak;

      const slowAudio = instances[0];
      expect(slowAudio?.pause).toHaveBeenCalledTimes(1);
      expect(slowAudio?.currentCanPlayThrough).toBeNull();
      expect(slowAudio?.currentOnError).toBeNull();
      expect(slowAudio?.play).not.toHaveBeenCalled();
      expect(speak).toHaveBeenCalledTimes(1);

      await vi.advanceTimersByTimeAsync(300);
      slowAudio?.capturedCanPlayThrough?.();
      await Promise.resolve();
      expect(slowAudio?.play).not.toHaveBeenCalled();

      const fastSpeak = speakQuestion({
        text: '正常読み込み問題',
        lang: 'ja-JP',
        audioUrl: '/content/audio/fast-load-regression.wav',
      });
      await vi.advanceTimersByTimeAsync(200);
      const fastAudio = instances[1];
      fastAudio?.currentCanPlayThrough?.();
      await fastSpeak;

      expect(fastAudio?.play).toHaveBeenCalledTimes(1);
      expect(speak).toHaveBeenCalledTimes(1);
    } finally {
      stopSpeaking();
      vi.useRealTimers();
    }
  });
});

describe('Local custom assets persistence and client-side compression', () => {
  const originalStorage = navigator.storage;
  const originalImage = globalThis.Image;
  const originalGetContext = HTMLCanvasElement.prototype.getContext;
  const originalToDataURL = HTMLCanvasElement.prototype.toDataURL;

  beforeEach(() => {
    localStorage.clear();
  });

  afterEach(() => {
    Object.defineProperty(navigator, 'storage', {
      configurable: true,
      value: originalStorage,
    });
    globalThis.Image = originalImage;
    HTMLCanvasElement.prototype.getContext = originalGetContext;
    HTMLCanvasElement.prototype.toDataURL = originalToDataURL;
    vi.restoreAllMocks();
  });

  it('calls navigator.storage.persist best-effort when saving local assets', async () => {
    const persist = vi.fn().mockResolvedValue(true);
    Object.defineProperty(navigator, 'storage', {
      configurable: true,
      value: { persist },
    });

    await saveLocalCustomAsset({
      id: 'local_persist_1',
      kind: 'mascot',
      name: 'テストキャラ',
      dataUrl: 'data:image/png;base64,iVBORw0KGgo=',
      active: true,
      createdAt: '2026-12-27T00:00:00Z',
    });

    expect(persist).toHaveBeenCalledTimes(1);
  });

  it('resizes PNG/JPEG, prevents Safari WebP-to-PNG bloat, and falls back safely on decode error', async () => {
    let drawnWidth = 0;
    let drawnHeight = 0;
    const drawImage = vi.fn((_img: unknown, _x: number, _y: number, w: number, h: number) => {
      drawnWidth = w;
      drawnHeight = h;
    });
    HTMLCanvasElement.prototype.getContext = vi.fn(
      () => ({ drawImage }) as unknown as CanvasRenderingContext2D,
    ) as unknown as typeof HTMLCanvasElement.prototype.getContext;

    const toDataURLSpy = vi.fn((type?: string) => `data:${type ?? 'image/png'};base64,SM`);
    HTMLCanvasElement.prototype.toDataURL = toDataURLSpy;

    class MockSuccessImage {
      naturalWidth = 1024;
      naturalHeight = 512;
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      set src(_val: string) {
        queueMicrotask(() => this.onload?.());
      }
    }
    globalThis.Image = MockSuccessImage as unknown as typeof Image;

    const pngFile = new File([new Uint8Array(256)], 'mascot.png', { type: 'image/png' });
    const compressedPng = await compressLocalAssetFile(pngFile);
    expect(drawnWidth).toBe(512);
    expect(drawnHeight).toBe(256);
    expect(compressedPng).toBe('data:image/png;base64,SM');

    const jpgFile = new File([new Uint8Array(256)], 'photo.jpg', { type: 'image/jpeg' });
    const compressedJpg = await compressLocalAssetFile(jpgFile);
    expect(toDataURLSpy).toHaveBeenCalledWith('image/jpeg', 0.86);
    expect(compressedJpg).toBe('data:image/jpeg;base64,SM');

    HTMLCanvasElement.prototype.toDataURL = vi.fn(
      () => `data:image/png;base64,${'A'.repeat(2048)}`,
    );
    const smallWebpFile = new File([new Uint8Array(64)], 'sticker.webp', { type: 'image/webp' });
    const nonBloatedWebp = await compressLocalAssetFile(smallWebpFile);
    expect(nonBloatedWebp.startsWith('data:image/webp;base64,')).toBe(true);

    class MockErrorImage {
      naturalWidth = 0;
      naturalHeight = 0;
      onload: (() => void) | null = null;
      onerror: (() => void) | null = null;
      set src(_val: string) {
        queueMicrotask(() => this.onerror?.());
      }
    }
    globalThis.Image = MockErrorImage as unknown as typeof Image;

    const fallback = await compressLocalAssetFile(pngFile);
    expect(fallback.startsWith('data:image/png;base64,')).toBe(true);
    expect(fallback).not.toBe('data:image/png;base64,SM');
  });
});

describe('HandwritingCanvas exports strokes only without guide text or mascot images', () => {
  const originalGetContext = HTMLCanvasElement.prototype.getContext;
  const originalToDataURL = HTMLCanvasElement.prototype.toDataURL;

  afterEach(() => {
    HTMLCanvasElement.prototype.getContext = originalGetContext;
    HTMLCanvasElement.prototype.toDataURL = originalToDataURL;
    vi.restoreAllMocks();
  });

  it('draws user stroke and never draws guide character or external images onto exported PNG', () => {
    const ctxByCanvas = new Map<
      HTMLCanvasElement,
      {
        fillText: ReturnType<typeof vi.fn>;
        drawImage: ReturnType<typeof vi.fn>;
        stroke: ReturnType<typeof vi.fn>;
        moveTo: ReturnType<typeof vi.fn>;
        lineTo: ReturnType<typeof vi.fn>;
      }
    >();

    HTMLCanvasElement.prototype.getContext = vi.fn(function (this: HTMLCanvasElement) {
      let existing = ctxByCanvas.get(this);
      if (!existing) {
        existing = {
          fillText: vi.fn(),
          drawImage: vi.fn(),
          stroke: vi.fn(),
          moveTo: vi.fn(),
          lineTo: vi.fn(),
        };
        ctxByCanvas.set(this, existing);
      }
      return {
        clearRect: vi.fn(),
        fillRect: vi.fn(),
        save: vi.fn(),
        restore: vi.fn(),
        setLineDash: vi.fn(),
        beginPath: vi.fn(),
        moveTo: existing.moveTo,
        lineTo: existing.lineTo,
        arc: vi.fn(),
        fill: vi.fn(),
        stroke: existing.stroke,
        fillText: existing.fillText,
        drawImage: existing.drawImage,
        createLinearGradient: vi.fn(() => ({ addColorStop: vi.fn() })),
      } as unknown as CanvasRenderingContext2D;
    }) as unknown as typeof HTMLCanvasElement.prototype.getContext;
    HTMLCanvasElement.prototype.toDataURL = vi.fn(() => 'data:image/png;base64,STROKES_ONLY');

    const onSubmit = vi.fn();
    const { container } = render(
      <HandwritingCanvas
        targetChar="あ"
        guideMode="trace"
        expectedStrokes={3}
        onSubmit={onSubmit}
      />,
    );

    const visibleCanvas = container.querySelector('canvas');
    if (!visibleCanvas) {
      throw new Error('visible handwriting canvas not found');
    }
    visibleCanvas.setPointerCapture = vi.fn();
    visibleCanvas.getBoundingClientRect = () =>
      ({
        left: 0,
        top: 0,
        width: 340,
        height: 340,
        right: 340,
        bottom: 340,
        x: 0,
        y: 0,
        toJSON: () => ({}),
      }) as DOMRect;

    const visibleCtx = ctxByCanvas.get(visibleCanvas);
    expect(visibleCtx?.fillText).toHaveBeenCalledWith('あ', expect.any(Number), expect.any(Number));

    const dispatchPointer = (type: string, clientX: number, clientY: number) => {
      const evt = new MouseEvent(type, { bubbles: true, clientX, clientY });
      Object.defineProperty(evt, 'pointerId', { value: 1 });
      fireEvent(visibleCanvas, evt);
    };

    dispatchPointer('pointerdown', 60, 60);
    dispatchPointer('pointermove', 160, 160);
    dispatchPointer('pointerup', 160, 160);

    fireEvent.click(screen.getByRole('button', { name: /できた/ }));

    expect(onSubmit).toHaveBeenCalledTimes(1);
    expect(onSubmit).toHaveBeenCalledWith(expect.any(Array), 'data:image/png;base64,STROKES_ONLY');

    const exportEntries = [...ctxByCanvas.entries()].filter(([canvas]) => canvas !== visibleCanvas);
    expect(exportEntries).toHaveLength(1);
    const exportCtx = exportEntries[0]?.[1];
    expect(exportCtx?.fillText).not.toHaveBeenCalled();
    expect(exportCtx?.drawImage).not.toHaveBeenCalled();
    expect(exportCtx?.stroke).toHaveBeenCalledTimes(2);
    expect(exportCtx?.moveTo).toHaveBeenCalledWith(expect.closeTo(60, 5), expect.closeTo(60, 5));
    expect(exportCtx?.lineTo).toHaveBeenCalledWith(expect.closeTo(160, 5), expect.closeTo(160, 5));
  });
});

describe('Parent LINE settings and device-only asset disclosure UI', () => {
  it('renders frequency selector, free-tier quota notice, avoids redundant click, and disables test button while sending', () => {
    const onChangeFrequency = vi.fn().mockResolvedValue(undefined);
    const onSendTestLine = vi.fn().mockResolvedValue(undefined);
    const lineData: LineReportPreviewResponse = {
      frequency: 'daily',
      preview: {
        id: 'rep_1',
        child_id: 'c1',
        date: '2026-12-27',
        trigger_source: 'manual',
        delivery_mode: 'preview_stub',
        status: 'preview',
        highlights: 'きょうは 5もん チャレンジしました！',
        best_handwriting_url: '',
        best_handwriting_char: '',
        trying_now: 'つぎの ステージに ちょうせんちゅう！',
        parent_url: 'https://fuwastudy.example.com/?parent=1',
        message_text: '【ふわスタ きょうの ひまり レポート】',
        created_at: '2026-12-27T10:00:00Z',
      },
      history: [],
    };

    const { rerender } = render(
      <ParentLineSettings
        lineData={lineData}
        savingFrequency={false}
        sendingTestLine={false}
        onChangeFrequency={onChangeFrequency}
        onSendTestLine={onSendTestLine}
      />,
    );

    expect(screen.getByText(/月200通/)).toBeTruthy();
    expect(screen.getByText(/グループ人数分/)).toBeTruthy();
    expect(screen.getByText(/ご家族（登録中のすべてのお子さま）共通の設定/)).toBeTruthy();

    fireEvent.click(screen.getByRole('button', { name: /毎日決まった時刻/ }));
    expect(onChangeFrequency).not.toHaveBeenCalled();

    fireEvent.click(screen.getByRole('button', { name: /平日のみ/ }));
    expect(onChangeFrequency).toHaveBeenCalledWith('weekdays');

    fireEvent.click(screen.getByRole('button', { name: /週1回（日曜）/ }));
    expect(onChangeFrequency).toHaveBeenCalledWith('weekly');

    fireEvent.click(screen.getByRole('button', { name: /オフ/ }));
    expect(onChangeFrequency).toHaveBeenCalledWith('off');

    rerender(
      <ParentLineSettings
        lineData={lineData}
        savingFrequency={false}
        sendingTestLine={true}
        onChangeFrequency={onChangeFrequency}
        onSendTestLine={onSendTestLine}
      />,
    );
    const sendingBtn = screen.getByRole('button', { name: /送信中/ }) as HTMLButtonElement;
    expect(sendingBtn.disabled).toBe(true);
  });

  afterEach(() => {
    cleanup();
    localStorage.clear();
    vi.restoreAllMocks();
  });

  it('clearly states device-only IndexedDB scope, Safari eviction risk, and conditional 512px fallback on parent settings tab', () => {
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

    expect(
      screen.getByText(
        /この端末内（IndexedDB）だけに保存され、サーバー送信や他端末同期は行われません/,
      ),
    ).toBeTruthy();
    expect(
      screen.getByText(/Safari のデータ消去や長期間未使用時は消えることがあります/),
    ).toBeTruthy();
    expect(
      screen.getByText(
        /保存時に長辺512px以下への最適化を試みますが.*縮小せず元画像のまま保存されます/,
      ),
    ).toBeTruthy();
  });
});
