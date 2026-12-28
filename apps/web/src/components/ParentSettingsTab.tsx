import { useEffect, useState } from 'react';
import { type AudioPreferences, JAPANESE_VOICES, VOICEVOX_CREDIT } from '../domain/audioVoice';
import { speakVoicePreview, stopSpeaking } from '../lib/audio';
import {
  loadAudioPreferences,
  subscribeAudioPreferences,
  updateAudioPreferences,
} from '../lib/audioPreferences';
import {
  type LocalCustomAsset,
  deleteLocalCustomAsset,
  setActiveLocalMascot,
} from '../lib/customAssets';
import type { RealRewardTicket } from '../types/api';

interface ParentSettingsTabProps {
  tickets: RealRewardTicket[];
  newTicketTitle: string;
  newTicketCrowns: number;
  assetKind: 'mascot' | 'sticker';
  assetName: string;
  localAssets: LocalCustomAsset[];
  audioPrefs?: AudioPreferences;
  onUpdateAudioPrefs?: (patch: Partial<AudioPreferences>) => void;
  onNewTicketTitleChange: (value: string) => void;
  onNewTicketCrownsChange: (value: number) => void;
  onAddTicket: () => Promise<void>;
  onRemoveTicket: (id: string) => Promise<void>;
  onAssetKindChange: (value: 'mascot' | 'sticker') => void;
  onAssetNameChange: (value: string) => void;
  onUploadLocalAsset: (e: React.ChangeEvent<HTMLInputElement>) => Promise<void>;
  onLocalAssetsChange: (assets: LocalCustomAsset[]) => void;
  onError: (msg: string) => void;
}

function ParentAudioSettingsCard({
  prefs,
  onUpdate,
}: {
  prefs: AudioPreferences;
  onUpdate: (patch: Partial<AudioPreferences>) => void;
}) {
  return (
    <section className="lg:col-span-2 bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="font-black text-slate-900">🔊 こえ・BGM せってい</h2>
          <p className="text-xs text-slate-600 mt-1">
            この端末での読み上げの声と、バックミュージック（BGM）を設定します。
          </p>
        </div>
        <button
          type="button"
          onClick={() => void speakVoicePreview(prefs.jaVoice)}
          className="px-4 py-2 rounded-xl bg-sky-600 text-white font-bold text-xs sm:text-sm cursor-pointer shadow-sm"
        >
          🔊 いまの声で ためしぎき
        </button>
      </div>

      <div>
        <div className="text-xs font-bold text-slate-700 mb-2">🎤 ふだんの 読み上げボイス</div>
        <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-2.5">
          {JAPANESE_VOICES.map((voice) => {
            const active = prefs.jaVoice === voice.id;
            return (
              <button
                key={voice.id}
                type="button"
                aria-pressed={active}
                onClick={() => onUpdate({ jaVoice: voice.id })}
                className={`text-left rounded-xl p-3 border-2 transition cursor-pointer ${
                  active
                    ? 'border-indigo-600 bg-indigo-50/70'
                    : 'border-slate-200 bg-slate-50 hover:border-slate-300'
                }`}
              >
                <div className="flex items-center justify-between gap-2">
                  <span className="font-black text-sm text-slate-900">
                    {voice.emoji} {voice.label}
                  </span>
                  {active && (
                    <span className="px-2 py-0.5 rounded-full bg-indigo-600 text-white text-[10px] font-black">
                      えらび中
                    </span>
                  )}
                </div>
                <div className="text-xs text-slate-600 mt-1">{voice.description}</div>
              </button>
            );
          })}
        </div>
      </div>

      <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
        <div className="flex items-center justify-between gap-3 rounded-xl bg-slate-50 p-3.5 border border-slate-200">
          <div>
            <div className="font-bold text-sm text-slate-900">👑 ボスせん・テストの はっきり声</div>
            <p className="text-xs text-slate-600 mt-0.5 leading-relaxed">
              おうかんチャレンジ・リベンジ・ぬきうちマスターでは、くせの少ない聞き取りやすい声に自動で切り替えます。
            </p>
          </div>
          <button
            type="button"
            aria-label="ボスせん・テストの はっきり声"
            aria-pressed={prefs.bossClearVoice}
            onClick={() => onUpdate({ bossClearVoice: !prefs.bossClearVoice })}
            className={`px-3.5 py-2 rounded-xl text-xs font-black whitespace-nowrap cursor-pointer ${
              prefs.bossClearVoice
                ? 'bg-indigo-600 text-white'
                : 'bg-white border border-slate-300 text-slate-700'
            }`}
          >
            {prefs.bossClearVoice ? 'ON' : 'OFF'}
          </button>
        </div>

        <div className="flex items-center justify-between gap-3 rounded-xl bg-slate-50 p-3.5 border border-slate-200">
          <div>
            <div className="font-bold text-sm text-slate-900">🎵 バックミュージック（BGM）</div>
            <p className="text-xs text-slate-600 mt-0.5 leading-relaxed">
              読み上げ中は自動で音量を下げ、じぶんで読む問題（おとオフ）では自動で一時停止します。
            </p>
          </div>
          <button
            type="button"
            aria-label="バックミュージック（BGM）"
            aria-pressed={prefs.bgmEnabled}
            onClick={() => onUpdate({ bgmEnabled: !prefs.bgmEnabled })}
            className={`px-3.5 py-2 rounded-xl text-xs font-black whitespace-nowrap cursor-pointer ${
              prefs.bgmEnabled
                ? 'bg-pink-500 text-white'
                : 'bg-white border border-slate-300 text-slate-700'
            }`}
          >
            {prefs.bgmEnabled ? 'ON' : 'OFF'}
          </button>
        </div>
      </div>

      <p className="text-[11px] text-slate-400">{VOICEVOX_CREDIT}</p>
    </section>
  );
}

export function ParentSettingsTab({
  tickets,
  newTicketTitle,
  newTicketCrowns,
  assetKind,
  assetName,
  localAssets,
  audioPrefs,
  onUpdateAudioPrefs,
  onNewTicketTitleChange,
  onNewTicketCrownsChange,
  onAddTicket,
  onRemoveTicket,
  onAssetKindChange,
  onAssetNameChange,
  onUploadLocalAsset,
  onLocalAssetsChange,
  onError,
}: ParentSettingsTabProps) {
  const [localAudioPrefs, setLocalAudioPrefs] = useState<AudioPreferences>(() =>
    loadAudioPreferences(),
  );

  useEffect(() => {
    const unsub = subscribeAudioPreferences(setLocalAudioPrefs);
    return () => {
      unsub();
      stopSpeaking();
    };
  }, []);

  const effectiveAudioPrefs = audioPrefs ?? localAudioPrefs;
  const handleUpdateAudioPrefs = (patch: Partial<AudioPreferences>) => {
    if (onUpdateAudioPrefs) {
      onUpdateAudioPrefs(patch);
      return;
    }
    setLocalAudioPrefs(updateAudioPreferences(patch));
  };

  return (
    <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
      <ParentAudioSettingsCard prefs={effectiveAudioPrefs} onUpdate={handleUpdateAudioPrefs} />

      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
        <h2 className="font-black text-slate-900">🎟️ リアルご褒美チケット設定</h2>
        <div className="flex flex-col gap-2">
          {tickets.map((t) => (
            <div
              key={t.id}
              className="flex items-center justify-between rounded-xl bg-slate-50 px-3.5 py-2.5 border"
            >
              <div>
                <div className="font-bold text-sm">{t.title}</div>
                <div className="text-xs text-slate-500">必要おうかん：{t.required_crowns}こ</div>
              </div>
              <button
                type="button"
                onClick={() => void onRemoveTicket(t.id)}
                className="text-xs font-bold text-rose-600 cursor-pointer"
              >
                削除
              </button>
            </div>
          ))}
        </div>
        <div className="flex flex-wrap gap-2">
          <input
            type="text"
            value={newTicketTitle}
            onChange={(e) => onNewTicketTitleChange(e.target.value)}
            placeholder="例：週末にパフェを食べに行く"
            className="flex-1 min-w-44 px-3 py-2 rounded-xl border border-slate-300 text-sm"
          />
          <input
            type="number"
            min={1}
            max={100}
            value={newTicketCrowns}
            onChange={(e) => onNewTicketCrownsChange(Number(e.target.value))}
            className="w-20 px-3 py-2 rounded-xl border border-slate-300 text-sm"
          />
          <button
            type="button"
            onClick={() => void onAddTicket()}
            className="px-4 py-2 rounded-xl bg-indigo-600 text-white font-bold text-sm cursor-pointer"
          >
            追加
          </button>
        </div>
      </section>

      <section className="bg-white rounded-2xl p-5 border border-slate-200 shadow-sm flex flex-col gap-4">
        <div>
          <h2 className="font-black text-slate-900">
            🖼️ 端末内カスタムキャラ＆シール登録（サーバー非送信）
          </h2>
          <p className="text-xs text-slate-600 mt-1 leading-relaxed">
            この端末内（IndexedDB）だけに保存され、サーバー送信や他端末同期は行われません。Safari
            のデータ消去や長期間未使用時は消えることがあります（PNG/JPEG/WebP・5MB以下。保存時に長辺512px以下への最適化を試みますが、再エンコード後にサイズが増える場合やデコードに失敗した場合は縮小せず元画像のまま保存されます）。
          </p>
        </div>

        <div className="flex flex-wrap gap-2">
          <select
            value={assetKind}
            onChange={(e) => onAssetKindChange(e.target.value as 'mascot' | 'sticker')}
            className="px-3 py-2 rounded-xl border border-slate-300 text-sm font-bold"
          >
            <option value="mascot">主役キャラとして使う</option>
            <option value="sticker">シール帳のシールとして使う</option>
          </select>
          <input
            type="text"
            value={assetName}
            onChange={(e) => onAssetNameChange(e.target.value)}
            placeholder="なまえ（例：うちの子キャラ）"
            className="flex-1 px-3 py-2 rounded-xl border border-slate-300 text-sm"
          />
        </div>

        <label className="inline-flex items-center justify-center px-4 py-3 rounded-xl border-2 border-dashed border-indigo-300 bg-indigo-50/50 text-indigo-700 font-bold text-sm cursor-pointer">
          <span>📁 ローカル画像を選んで端末内に登録</span>
          <input
            type="file"
            accept="image/png,image/jpeg,image/webp"
            onChange={(e) => void onUploadLocalAsset(e)}
            className="hidden"
          />
        </label>

        <div className="flex flex-col gap-2">
          {localAssets.map((asset) => (
            <div
              key={asset.id}
              className="flex items-center justify-between rounded-xl bg-slate-50 p-2.5 border"
            >
              <div className="flex items-center gap-3">
                <img
                  src={asset.dataUrl}
                  alt={asset.name}
                  className="w-12 h-12 rounded-xl object-cover"
                />
                <div>
                  <div className="font-bold text-sm">{asset.name}</div>
                  <div className="text-xs text-slate-500">
                    {asset.kind === 'mascot' ? '主役キャラ' : 'シール'} ・ 端末内保存
                  </div>
                </div>
              </div>
              <div className="flex items-center gap-2">
                {asset.kind === 'mascot' && (
                  <button
                    type="button"
                    onClick={async () => {
                      onError('');
                      try {
                        const updated = await setActiveLocalMascot(asset.active ? null : asset.id);
                        onLocalAssetsChange(updated);
                      } catch (err) {
                        onError(
                          err instanceof Error ? err.message : '端末内設定の更新に失敗しました',
                        );
                      }
                    }}
                    className={`px-3 py-1 rounded-lg text-xs font-bold cursor-pointer ${
                      asset.active ? 'bg-indigo-600 text-white' : 'bg-white border text-slate-700'
                    }`}
                  >
                    {asset.active ? '使用中' : '使う'}
                  </button>
                )}
                <button
                  type="button"
                  onClick={async () => {
                    onError('');
                    try {
                      const updated = await deleteLocalCustomAsset(asset.id);
                      onLocalAssetsChange(updated);
                    } catch (err) {
                      onError(
                        err instanceof Error ? err.message : '端末内画像の削除に失敗しました',
                      );
                    }
                  }}
                  className="text-xs font-bold text-rose-600 cursor-pointer"
                >
                  削除
                </button>
              </div>
            </div>
          ))}
        </div>
      </section>
    </div>
  );
}
