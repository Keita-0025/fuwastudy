import { fireEvent, render, screen } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { AdventureMap } from '../components/AdventureMap';
import { DiscoveryReview } from '../components/DiscoveryReview';
import { PlaySession } from '../components/PlaySession';
import {
  MAX_LOCAL_ASSET_BYTES,
  deleteLocalCustomAsset,
  listLocalCustomAssets,
  saveLocalCustomAsset,
  validateLocalAssetFile,
} from '../lib/customAssets';
import { enqueueAttempt, flushAttemptQueue, listQueuedAttempts } from '../lib/offlineQueue';
import type { AttemptInput, PlaySession as PlaySessionData } from '../types/api';

function requireDefined<T>(value: T | undefined, label: string): T {
  if (value === undefined) {
    throw new Error(`Expected ${label} to be defined`);
  }
  return value;
}

describe('DiscoveryReview enforces active touch discovery without passive answers', () => {
  it('math_ten_box requires strawberry moves before unlocking revenge button', () => {
    const onComplete = vi.fn();
    render(
      <DiscoveryReview
        config={{
          type: 'math_ten_box',
          prompt: 'いちごを ゆびで うごかして 10の はこを まんたんにしよう！',
          data: { left_count: 8, right_count: 3, box_capacity: 10 },
        }}
        onComplete={onComplete}
      />,
    );

    expect(screen.queryByText(/リベンジに ちょうせん/)).toBeNull();
    expect(document.body.textContent).not.toContain('❌');

    fireEvent.click(
      requireDefined(screen.getAllByRole('button', { name: '🍓' })[0], 'first berry'),
    );
    expect(screen.queryByText(/リベンジに ちょうせん/)).toBeNull();

    fireEvent.click(
      requireDefined(screen.getAllByRole('button', { name: '🍓' })[0], 'second berry'),
    );
    fireEvent.click(screen.getByRole('button', { name: /リベンジに ちょうせん/ }));
    expect(onComplete).toHaveBeenCalledTimes(1);
  });

  it('subtraction discovery never shows zero-tap unlock or addition text', () => {
    const onComplete = vi.fn();
    render(
      <DiscoveryReview
        difficultyTag="sub_remain"
        config={{
          type: 'math_ten_box',
          prompt: 'いちごを よけて のこりを たしかめよう！',
          data: { left_count: 5, right_count: 2, box_capacity: 5 },
        }}
        onComplete={onComplete}
      />,
    );

    expect(screen.queryByText(/リベンジに ちょうせん/)).toBeNull();
    const btns = screen.getAllByRole('button', { name: '🍓' });
    fireEvent.click(requireDefined(btns[0], 'first subtraction berry'));
    expect(screen.queryByText(/リベンジに ちょうせん/)).toBeNull();
    fireEvent.click(requireDefined(btns[1], 'second subtraction berry'));
    expect(document.body.textContent).not.toContain('あわせて');
    fireEvent.click(screen.getByRole('button', { name: /リベンジに ちょうせん/ }));
    expect(onComplete).toHaveBeenCalledTimes(1);
  });

  it('sentence_blocks unlocks revenge only after opening all 3 picture blocks', () => {
    const onComplete = vi.fn();
    render(
      <DiscoveryReview
        config={{
          type: 'sentence_blocks',
          prompt: 'ブロックを タップして わけてみよう',
          data: { who: '🐶 いぬ は', what: '🦴 ほね を', action: '🤲 もつ' },
        }}
        onComplete={onComplete}
      />,
    );

    expect(screen.queryByText(/リベンジに ちょうせん/)).toBeNull();
    for (const btn of screen.getAllByRole('button', { name: /タップ/ })) {
      fireEvent.click(btn);
    }
    fireEvent.click(screen.getByRole('button', { name: /リベンジに ちょうせん/ }));
    expect(onComplete).toHaveBeenCalledTimes(1);
  });
});

describe('PlaySession enforces rapid-tap guard, no red cross, and graceful retreat', () => {
  it('blocks rapid tap in crown_test without showing ❌', () => {
    const session: PlaySessionData = {
      session_id: 's_test',
      subject_id: 'math',
      mode: 'crown_test',
      intro_gear_active: false,
      no_hint: true,
      questions: [
        {
          id: 'q1',
          skill_id: 'math_add_1_2',
          subject_id: 'math',
          layer: 1,
          format: 'choice',
          prompt: '1 + 2 = ？',
          speak_text: 'いち たす に は？',
          speak_lang: 'ja-JP',
          audio_off: false,
          allow_audio_read: true,
          target_response_ms: 4000,
          options: [
            { id: 'opt_3', label: '3' },
            { id: 'opt_4', label: '4' },
          ],
          answer_id: 'opt_3',
          role: 'crown_test',
        },
      ],
    };

    render(
      <PlaySession
        session={session}
        themeId="sky"
        equippedAccessories={[]}
        catalog={[]}
        onFinish={vi.fn()}
        onExit={vi.fn()}
      />,
    );

    fireEvent.click(screen.getByRole('button', { name: '3' }));
    expect(screen.getByText(/じっくり みてから えらぼうね/)).toBeTruthy();
    expect(document.body.textContent).not.toContain('❌');
  });

  it('revenge mode starts with DiscoveryReview before revealing the revenge question', () => {
    const session: PlaySessionData = {
      session_id: 's_revenge',
      subject_id: 'reading',
      mode: 'revenge',
      intro_gear_active: false,
      no_hint: true,
      questions: [
        {
          id: 'q_read_dog_meat',
          skill_id: 'read_dog_meat',
          subject_id: 'reading',
          layer: 2,
          format: 'sentence_picture',
          prompt: 'いぬ は ほね を もつ',
          speak_text: 'いぬ は ほね を もつ',
          speak_lang: 'ja-JP',
          audio_off: true,
          allow_audio_read: false,
          target_response_ms: 9000,
          options: [
            { id: 'opt_1', label: 'いぬが ほねを もっている', emoji: '🐶🦴' },
            { id: 'opt_2', label: 'ねこが ねている', emoji: '🐱💤' },
          ],
          answer_id: 'opt_1',
          role: 'revenge',
          discovery: {
            type: 'sentence_blocks',
            prompt: 'ぶろっくに わけて えを イメージしよう！',
            data: { who: '🐶 いぬ は', what: '🦴 ほね を', action: '🤲 もつ' },
          },
        },
      ],
    };

    render(
      <PlaySession
        session={session}
        themeId="pink"
        equippedAccessories={[]}
        catalog={[]}
        onFinish={vi.fn()}
        onExit={vi.fn()}
      />,
    );

    expect(screen.getByText(/ゆびで さわって みつけよう/)).toBeTruthy();
    for (const btn of screen.getAllByRole('button', { name: /タップ/ })) {
      fireEvent.click(btn);
    }
    fireEvent.click(screen.getByRole('button', { name: /リベンジに ちょうせん/ }));
    expect(screen.getByText('いぬ は ほね を もつ')).toBeTruthy();
    expect(screen.queryByRole('button', { name: /もういっかい/ })).toBeNull();
  });

  it('disables audio buttons and option speakers when allow_audio_read is false', () => {
    const session: PlaySessionData = {
      session_id: 's_silent',
      subject_id: 'thinking',
      mode: 'practice',
      intro_gear_active: false,
      no_hint: false,
      questions: [
        {
          id: 'q_silent',
          skill_id: 'think_zero_add',
          subject_id: 'thinking',
          layer: 3,
          format: 'thinking_choice',
          prompt: 'ねこ は みるく を のむ',
          speak_text: 'ねこ は みるく を のむ',
          speak_lang: 'ja-JP',
          audio_off: false,
          allow_audio_read: false,
          target_response_ms: 10000,
          options: [
            { id: 'opt_1', label: 'ねこが みるくを のむ', emoji: '🐱🥛' },
            { id: 'opt_2', label: 'いぬが ねる', emoji: '🐶💤' },
          ],
          answer_id: 'opt_1',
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
        onFinish={vi.fn()}
        onExit={vi.fn()}
      />,
    );

    expect(screen.getByText(/おとオフ/)).toBeTruthy();
    expect(screen.queryByRole('button', { name: /もういっかい/ })).toBeNull();
    expect(screen.queryByRole('button', { name: /よみあげる/ })).toBeNull();
  });
});

describe('AdventureMap switches subjects, launches unlocked stages, and disables locked stages', () => {
  it('starts unlocked stage with unit_id and disables locked stage buttons', () => {
    const onStartSubject = vi.fn();
    render(
      <AdventureMap
        subjects={[
          {
            id: 'math',
            name: 'さんすう',
            icon: '🍓',
            layer_default: 1,
            wave: 1,
            enabled: true,
            color: '#fb923c',
          },
          {
            id: 'clock',
            name: 'とけい',
            icon: '⏰',
            layer_default: 1,
            wave: 1,
            enabled: true,
            color: '#a78bfa',
          },
        ]}
        units={[
          {
            id: 'math-u1',
            subject_id: 'math',
            title: '10までのかず',
            order: 1,
            skill_ids: ['math_num_zero'],
            crown_test_ready: true,
            unlocked: true,
            boss_cleared: false,
            cleared_count: 3,
            mastered_count: 1,
            total_count: 5,
            stage_status: 'boss_ready',
          },
          {
            id: 'math-u2',
            subject_id: 'math',
            title: '1けた たしざん',
            order: 2,
            skill_ids: ['math_add_1_2'],
            crown_test_ready: false,
            unlocked: false,
            boss_cleared: false,
            cleared_count: 0,
            mastered_count: 0,
            total_count: 5,
            stage_status: 'locked',
          },
          {
            id: 'clock-u1',
            subject_id: 'clock',
            title: 'なんじ・なんじはん',
            order: 1,
            skill_ids: ['clock_short_3'],
            crown_test_ready: false,
            unlocked: true,
            boss_cleared: false,
            cleared_count: 0,
            mastered_count: 0,
            total_count: 5,
            stage_status: 'active',
          },
        ]}
        skills={[]}
        introGearActive
        onStartSubject={onStartSubject}
      />,
    );

    const lockedBtn = screen.getByRole('button', { name: /まえの ステージの/ });
    expect((lockedBtn as HTMLButtonElement).disabled).toBe(true);

    fireEvent.click(screen.getByRole('button', { name: /▶ れんしゅう/ }));
    expect(onStartSubject).toHaveBeenCalledWith('math', 'practice', 'math-u1');

    fireEvent.click(screen.getByRole('button', { name: /👑 ボスせん/ }));
    expect(onStartSubject).toHaveBeenCalledWith('math', 'crown_test', 'math-u1');

    fireEvent.click(screen.getByRole('button', { name: /とけい/ }));
    expect(screen.getByText('なんじ・なんじはん')).toBeTruthy();
  });
});

describe('Device-only custom assets validate file constraints and never perform network uploads', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it('rejects non-image MIME types and oversized files', () => {
    const badMime = new File(['abc'], 'bad.svg', { type: 'image/svg+xml' });
    expect(validateLocalAssetFile(badMime)).not.toBeNull();

    const okPng = new File(['png'], 'ok.png', { type: 'image/png' });
    expect(validateLocalAssetFile(okPng)).toBeNull();

    const exactLimit = new File([new Uint8Array(MAX_LOCAL_ASSET_BYTES)], 'exact.webp', {
      type: 'image/webp',
    });
    expect(validateLocalAssetFile(exactLimit)).toBeNull();

    const overLimit = new File([new Uint8Array(MAX_LOCAL_ASSET_BYTES + 1)], 'oversized.jpg', {
      type: 'image/jpeg',
    });
    expect(validateLocalAssetFile(overLimit)).not.toBeNull();
  });

  it('stores and deletes custom mascot locally without calling fetch', async () => {
    const fetchSpy = vi.spyOn(globalThis, 'fetch');
    const saved = await saveLocalCustomAsset({
      id: 'local_test_1',
      kind: 'mascot',
      name: 'うちの子キャラ',
      dataUrl: 'data:image/png;base64,iVBORw0KGgo=',
      active: true,
      createdAt: '2026-12-27T00:00:00Z',
    });
    expect(saved).toHaveLength(1);
    expect(requireDefined(saved[0], 'saved asset').active).toBe(true);
    expect(fetchSpy).not.toHaveBeenCalled();

    const listed = await listLocalCustomAssets();
    expect(listed).toHaveLength(1);

    const afterDel = await deleteLocalCustomAsset('local_test_1');
    expect(afterDel).toHaveLength(0);
    expect(fetchSpy).not.toHaveBeenCalled();
    fetchSpy.mockRestore();
  });
});

describe('Offline attempt queue guarantees delivery, serialization, and cleanup', () => {
  beforeEach(() => {
    localStorage.clear();
  });

  it('enqueues attempts and flushes them in batch without duplication', async () => {
    const ev: AttemptInput = {
      client_event_id: 'ev_offline_1',
      session_id: 's1',
      question_id: 'q_math_add_1_2',
      skill_id: 'math_add_1_2',
      subject_id: 'math',
      mode: 'practice',
      selected_id: 'opt_3',
      expected_id: 'opt_3',
      is_correct: true,
      response_ms: 1500,
      used_hint: false,
      discovery_completed: false,
      answered_at: '2026-12-27T00:00:00Z',
    };
    await enqueueAttempt(ev);
    expect(await listQueuedAttempts()).toHaveLength(1);

    const sentBatches: AttemptInput[][] = [];
    const count = await flushAttemptQueue(async (batch) => {
      sentBatches.push(batch);
    });
    expect(count).toBe(1);
    const firstBatch = requireDefined(sentBatches[0], 'first batch');
    expect(requireDefined(firstBatch[0], 'first event').client_event_id).toBe('ev_offline_1');
    expect(await listQueuedAttempts()).toHaveLength(0);
  });
});
