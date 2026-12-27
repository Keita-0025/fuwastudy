import { AnimatePresence, motion } from 'framer-motion';
import { useEffect, useRef, useState } from 'react';
import { computeDefaultLocalStickerPosition, normalizeStickerPoint } from '../domain/geometry';
import {
  SHARD_EXCHANGE_TICKET_COST,
  SHARD_EXCHANGE_TICKET_ID,
  computeGachaPityRemaining,
  partitionCatalogByOwnership,
} from '../domain/rewardsAndHome';
import { playSparkleChime } from '../lib/audio';
import type { LocalCustomAsset } from '../lib/customAssets';
import { THEME_PALETTES } from '../lib/themes';
import type { GachaItem, GachaPullResponse, RewardState, StickerPlacement } from '../types/api';
import { MascotStage } from './MascotStage';

interface GachaAndStickersProps {
  reward: RewardState;
  localStickers: LocalCustomAsset[];
  customMascotUrl?: string | null;
  customMascotName?: string | null;
  onPullGacha: (useTicket: boolean) => Promise<GachaPullResponse>;
  onExchangeShard: (itemId: string) => Promise<void>;
  onToggleAccessory: (itemId: string) => Promise<void>;
  onToggleFurniture: (itemId: string) => Promise<void>;
  onSaveStickers: (placements: StickerPlacement[]) => Promise<void>;
  onMoveLocalSticker: (assetId: string, x: number, y: number) => Promise<void>;
  onBack: () => void;
}

function GachaTab({
  reward,
  unownedItems,
  pullResult,
  busy,
  errMsg,
  onPull,
  onExchangeShard,
}: {
  reward: RewardState;
  unownedItems: GachaItem[];
  pullResult: GachaPullResponse | null;
  busy: boolean;
  errMsg: string;
  onPull: (useTicket: boolean) => Promise<void>;
  onExchangeShard: (itemId: string) => Promise<void>;
}) {
  const pityLeft = computeGachaPityRemaining(reward.pity_counter);

  return (
    <div className="fuwa-glass rounded-3xl p-6 flex flex-col items-center gap-5">
      <div className="text-center">
        <h2 className="text-2xl font-black text-slate-800">✨ ほしのしずく ガチャ ✨</h2>
        <p className="text-sm font-bold text-slate-600 mt-1">
          ★シール ／ ★★きせかえ＆かぐ ／ ★★★レアおうち・ともだち
        </p>
        <div className="mt-2 inline-flex items-center gap-2 px-4 py-1 rounded-full bg-purple-100 text-purple-800 text-xs font-black">
          🌟 あと {pityLeft}かい で ★★★ かくてい！（10かいてんじょう・みしょじゆうせん）
        </div>
      </div>

      <div className="flex flex-wrap justify-center gap-3">
        <button
          type="button"
          disabled={busy || reward.stones < 50}
          onClick={() => void onPull(false)}
          className="fuwa-btn px-7 py-4 rounded-3xl bg-gradient-to-r from-pink-500 via-fuchsia-500 to-purple-500 text-white font-black text-lg shadow-xl disabled:opacity-40 cursor-pointer"
        >
          💎 50で ガチャを まわす！
        </button>
        {reward.gacha_tickets > 0 && (
          <button
            type="button"
            disabled={busy}
            onClick={() => void onPull(true)}
            className="fuwa-btn px-7 py-4 rounded-3xl bg-gradient-to-r from-amber-400 to-orange-500 text-white font-black text-lg shadow-xl cursor-pointer"
          >
            🎫 チケットで まわす！
          </button>
        )}
      </div>

      {errMsg && <div className="text-rose-600 font-bold text-sm">{errMsg}</div>}

      <AnimatePresence>
        {pullResult && (
          <motion.div
            key={`${pullResult.item.id}-${reward.stones}-${reward.shards}`}
            initial={{ opacity: 0, scale: 0.7 }}
            animate={{ opacity: 1, scale: 1 }}
            className="rounded-3xl bg-white border-4 border-amber-300 p-6 text-center shadow-2xl max-w-sm w-full"
          >
            <div className="text-xs font-black text-amber-600 mb-1">
              {'★'.repeat(pullResult.item.rarity)}{' '}
              {pullResult.pity_triggered ? '🌟 てんじょう ★★★ かくてい！' : 'ゲット！'}
            </div>
            <div className="text-7xl my-2">{pullResult.item.emoji}</div>
            <div className="text-xl font-black text-slate-800">{pullResult.item.name}</div>
            <div className="text-sm font-bold text-slate-500 mt-1">
              {pullResult.item.description}
            </div>
            {pullResult.is_duplicate && (
              <div className="mt-3 px-3 py-1.5 rounded-xl bg-purple-100 text-purple-800 text-xs font-black">
                ✨ ダブりきゅうさい！ほしのかけら +{pullResult.shards_awarded}
              </div>
            )}
          </motion.div>
        )}
      </AnimatePresence>

      <div className="w-full pt-4 border-t border-slate-200/70">
        <h3 className="font-black text-slate-800 text-sm mb-3">
          ✨ ほしのかけら こうかん（いま {reward.shards}こ）
        </h3>
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
          <button
            type="button"
            disabled={busy || reward.shards < SHARD_EXCHANGE_TICKET_COST}
            onClick={() => void onExchangeShard(SHARD_EXCHANGE_TICKET_ID)}
            className="fuwa-btn rounded-2xl bg-amber-50 p-3 border-2 border-amber-200 flex flex-col items-center gap-1 disabled:opacity-45 cursor-pointer"
          >
            <span className="text-3xl">🎫</span>
            <span className="text-xs font-black text-slate-800 text-center">ガチャチケット</span>
            <span className="text-[11px] font-bold text-amber-700">
              ✨ {SHARD_EXCHANGE_TICKET_COST}こ
            </span>
          </button>
          {unownedItems.slice(0, 7).map((item) => (
            <button
              key={item.id}
              type="button"
              disabled={busy || reward.shards < item.shard_cost}
              onClick={() => void onExchangeShard(item.id)}
              className="fuwa-btn rounded-2xl bg-white p-3 border-2 border-purple-100 flex flex-col items-center gap-1 disabled:opacity-45 cursor-pointer"
            >
              <span className="text-3xl">{item.emoji}</span>
              <span className="text-xs font-black text-slate-800 text-center">{item.name}</span>
              <span className="text-[11px] font-bold text-purple-600">✨ {item.shard_cost}こ</span>
            </button>
          ))}
        </div>
      </div>
    </div>
  );
}

function DressupTab({
  reward,
  customMascotUrl,
  customMascotName,
  ownedAccessories,
  ownedRoomItems,
  onToggleAccessory,
  onToggleFurniture,
}: {
  reward: RewardState;
  customMascotUrl?: string | null;
  customMascotName?: string | null;
  ownedAccessories: GachaItem[];
  ownedRoomItems: GachaItem[];
  onToggleAccessory: (itemId: string) => Promise<void>;
  onToggleFurniture: (itemId: string) => Promise<void>;
}) {
  return (
    <div className="fuwa-glass rounded-3xl p-6 grid grid-cols-1 md:grid-cols-2 gap-6 items-center">
      <div className="flex flex-col items-center gap-3">
        <MascotStage
          themeId={reward.theme_id}
          customMascotUrl={customMascotUrl}
          customMascotName={customMascotName}
          equippedAccessories={reward.equipped_accessories}
          catalog={reward.catalog}
          mood="cheer"
          speechBubble="きせかえた すがたで もんだい がめんにも とうじょうするよ！"
        />
      </div>

      <div className="flex flex-col gap-4">
        <div>
          <h3 className="font-black text-slate-800 mb-2">👑 きせかえ パーツ</h3>
          <div className="flex flex-wrap gap-2">
            {ownedAccessories.map((acc) => {
              const equipped = reward.equipped_accessories.includes(acc.id);
              return (
                <button
                  key={acc.id}
                  type="button"
                  onClick={() => void onToggleAccessory(acc.id)}
                  className={`fuwa-btn px-4 py-2 rounded-2xl border-2 font-black text-sm flex items-center gap-1.5 cursor-pointer ${
                    equipped
                      ? 'bg-pink-500 text-white border-pink-500'
                      : 'bg-white text-slate-700 border-pink-200'
                  }`}
                >
                  <span>{acc.emoji}</span>
                  <span>{acc.name}</span>
                </button>
              );
            })}
          </div>
        </div>

        <div>
          <h3 className="font-black text-slate-800 mb-2">🏰 おへやの かぐ・レアおうち</h3>
          <div className="flex flex-wrap gap-2">
            {ownedRoomItems.map((fur) => {
              const placed = reward.room_furniture.includes(fur.id);
              return (
                <button
                  key={fur.id}
                  type="button"
                  onClick={() => void onToggleFurniture(fur.id)}
                  className={`fuwa-btn px-4 py-2 rounded-2xl border-2 font-black text-sm flex items-center gap-1.5 cursor-pointer ${
                    placed
                      ? 'bg-sky-500 text-white border-sky-500'
                      : 'bg-white text-slate-700 border-sky-200'
                  }`}
                >
                  <span>{fur.emoji}</span>
                  <span>{fur.name}</span>
                </button>
              );
            })}
          </div>
        </div>
      </div>
    </div>
  );
}

function StickersTab({
  catalog,
  ownedStickers,
  localStickers,
  placements,
  onAddSticker,
  onSaveStickers,
  onUpdateCatalogPosition,
  onMoveLocalSticker,
}: {
  catalog: GachaItem[];
  ownedStickers: GachaItem[];
  localStickers: LocalCustomAsset[];
  placements: StickerPlacement[];
  onAddSticker: (itemId: string) => void;
  onSaveStickers: (placements: StickerPlacement[]) => Promise<void>;
  onUpdateCatalogPosition: (id: string, x: number, y: number) => void;
  onMoveLocalSticker: (assetId: string, x: number, y: number) => Promise<void>;
}) {
  const [dragging, setDragging] = useState<{ kind: 'catalog' | 'local'; id: string } | null>(null);
  const [localPositions, setLocalPositions] = useState<Record<string, { x: number; y: number }>>(
    {},
  );
  const boardRef = useRef<HTMLDivElement | null>(null);

  const handleBoardPointerMove = (e: React.PointerEvent<HTMLDivElement>) => {
    if (!dragging || !boardRef.current) return;
    const pos = normalizeStickerPoint(
      e.clientX,
      e.clientY,
      boardRef.current.getBoundingClientRect(),
    );
    if (dragging.kind === 'catalog') {
      onUpdateCatalogPosition(dragging.id, pos.x, pos.y);
    } else {
      setLocalPositions((prev) => ({ ...prev, [dragging.id]: pos }));
    }
  };

  const finishDrag = () => {
    if (dragging?.kind === 'local') {
      const pos = localPositions[dragging.id];
      if (pos) {
        void onMoveLocalSticker(dragging.id, pos.x, pos.y);
      }
    }
    setDragging(null);
  };

  return (
    <div className="fuwa-glass rounded-3xl p-5 flex flex-col gap-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="text-lg font-black text-slate-800">📓 じゆうに はれる シールちょう</h2>
        <button
          type="button"
          onClick={() => {
            playSparkleChime('correct');
            void onSaveStickers(placements);
          }}
          className="fuwa-btn px-5 py-2 rounded-full bg-gradient-to-r from-emerald-400 to-teal-500 text-white font-black text-sm shadow cursor-pointer"
        >
          💾 ばしょを ほぞん
        </button>
      </div>

      <div
        ref={boardRef}
        onPointerMove={handleBoardPointerMove}
        onPointerUp={finishDrag}
        onPointerCancel={finishDrag}
        onPointerLeave={finishDrag}
        className="relative w-full h-80 rounded-3xl bg-[radial-gradient(#fbcfe8_1.5px,transparent_1.5px)] [background-size:20px_20px] bg-white border-4 border-pink-200 shadow-inner overflow-hidden touch-none"
      >
        {placements.map((p) => {
          const item = catalog.find((c) => c.id === p.item_id);
          if (!item) return null;
          return (
            <button
              key={p.id}
              type="button"
              onPointerDown={(e) => {
                e.currentTarget.setPointerCapture(e.pointerId);
                setDragging({ kind: 'catalog', id: p.id });
              }}
              style={{
                left: `${p.x * 100}%`,
                top: `${p.y * 100}%`,
                transform: `translate(-50%, -50%) rotate(${p.rotation}deg) scale(${p.scale})`,
              }}
              className="absolute text-5xl cursor-grab active:cursor-grabbing drop-shadow-md select-none"
              title="ドラッグで うごかせるよ"
            >
              {item.emoji}
            </button>
          );
        })}
        {localStickers.map((ls, idx) => {
          const fallbackPos = computeDefaultLocalStickerPosition(idx);
          const pos = localPositions[ls.id] ?? {
            x: ls.x ?? fallbackPos.x,
            y: ls.y ?? fallbackPos.y,
          };
          return (
            <button
              key={ls.id}
              type="button"
              onPointerDown={(e) => {
                e.currentTarget.setPointerCapture(e.pointerId);
                setDragging({ kind: 'local', id: ls.id });
              }}
              style={{ left: `${pos.x * 100}%`, top: `${pos.y * 100}%` }}
              className="absolute w-16 h-16 -translate-x-1/2 -translate-y-1/2 cursor-grab active:cursor-grabbing"
            >
              <img
                src={ls.dataUrl}
                alt={ls.name}
                draggable={false}
                className="w-full h-full rounded-2xl object-cover border-2 border-white shadow-md pointer-events-none"
              />
            </button>
          );
        })}
      </div>

      <div className="flex flex-wrap gap-2 items-center">
        <span className="text-xs font-black text-slate-600">タップして ぺたっ：</span>
        {ownedStickers.map((stk) => (
          <button
            key={stk.id}
            type="button"
            onClick={() => onAddSticker(stk.id)}
            className="fuwa-btn px-3 py-2 rounded-2xl bg-white border-2 border-pink-200 text-2xl shadow-sm cursor-pointer"
            title={stk.name}
          >
            {stk.emoji}
          </button>
        ))}
      </div>
    </div>
  );
}

export function GachaAndStickers({
  reward,
  localStickers,
  customMascotUrl,
  customMascotName,
  onPullGacha,
  onExchangeShard,
  onToggleAccessory,
  onToggleFurniture,
  onSaveStickers,
  onMoveLocalSticker,
  onBack,
}: GachaAndStickersProps) {
  const palette = THEME_PALETTES[reward.theme_id];
  const [subTab, setSubTab] = useState<'gacha' | 'dressup' | 'stickers'>('gacha');
  const [pullResult, setPullResult] = useState<GachaPullResponse | null>(null);
  const [busy, setBusy] = useState(false);
  const [errMsg, setErrMsg] = useState('');
  const [placements, setPlacements] = useState<StickerPlacement[]>(reward.sticker_placements);

  useEffect(() => {
    setPlacements(reward.sticker_placements);
  }, [reward.sticker_placements]);

  const { ownedStickers, ownedAccessories, ownedRoomItems, unownedItems } =
    partitionCatalogByOwnership(reward.catalog, reward.owned_item_ids);

  const handlePull = async (useTicket: boolean) => {
    setBusy(true);
    setErrMsg('');
    try {
      const res = await onPullGacha(useTicket);
      setPullResult(res);
      playSparkleChime(res.item.rarity === 3 ? 'fanfare' : 'correct');
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : 'ガチャにしっぱいしました');
    } finally {
      setBusy(false);
    }
  };

  const handleExchangeShard = async (itemId: string) => {
    setBusy(true);
    setErrMsg('');
    try {
      await onExchangeShard(itemId);
      playSparkleChime('correct');
    } catch (err) {
      setErrMsg(err instanceof Error ? err.message : 'かけらのこうかんにしっぱいしました');
    } finally {
      setBusy(false);
    }
  };

  const addStickerToBoard = (itemId: string) => {
    const next: StickerPlacement = {
      id: `stk_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`,
      item_id: itemId,
      x: 0.25 + Math.random() * 0.5,
      y: 0.25 + Math.random() * 0.5,
      scale: 1,
      rotation: Math.round(Math.random() * 24 - 12),
    };
    setPlacements((prev) => [...prev, next]);
    playSparkleChime('tap');
  };

  return (
    <div
      className={`fuwa-kid-noselect min-h-screen bg-gradient-to-br ${palette.bgGradient} p-4 sm:p-6`}
    >
      <div className="max-w-4xl mx-auto flex flex-col gap-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <button
            type="button"
            onClick={onBack}
            className="fuwa-btn px-4 py-2 rounded-full bg-white/95 font-black text-slate-700 shadow cursor-pointer"
          >
            ← おへやへ もどる
          </button>
          <div className="flex items-center gap-2">
            <span className="fuwa-glass px-4 py-1.5 rounded-full font-black text-slate-800">
              💎 {reward.stones}
            </span>
            <span className="fuwa-glass px-4 py-1.5 rounded-full font-black text-purple-700">
              ✨ かけら {reward.shards}
            </span>
            <span className="fuwa-glass px-4 py-1.5 rounded-full font-black text-amber-700">
              🎫 {reward.gacha_tickets}
            </span>
          </div>
        </div>

        <div className="flex gap-2 justify-center">
          {(
            [
              ['gacha', '🎰 まほうガチャ'],
              ['dressup', '👗 きせかえ＆おへや'],
              ['stickers', '📓 シールちょう'],
            ] as const
          ).map(([key, label]) => (
            <button
              key={key}
              type="button"
              onClick={() => setSubTab(key)}
              className={`fuwa-btn px-5 py-2.5 rounded-full font-black text-sm sm:text-base shadow cursor-pointer ${
                subTab === key ? 'bg-pink-500 text-white' : 'bg-white/90 text-slate-700'
              }`}
            >
              {label}
            </button>
          ))}
        </div>

        {subTab === 'gacha' && (
          <GachaTab
            reward={reward}
            unownedItems={unownedItems}
            pullResult={pullResult}
            busy={busy}
            errMsg={errMsg}
            onPull={handlePull}
            onExchangeShard={handleExchangeShard}
          />
        )}

        {subTab === 'dressup' && (
          <DressupTab
            reward={reward}
            customMascotUrl={customMascotUrl}
            customMascotName={customMascotName}
            ownedAccessories={ownedAccessories}
            ownedRoomItems={ownedRoomItems}
            onToggleAccessory={onToggleAccessory}
            onToggleFurniture={onToggleFurniture}
          />
        )}

        {subTab === 'stickers' && (
          <StickersTab
            catalog={reward.catalog}
            ownedStickers={ownedStickers}
            localStickers={localStickers}
            placements={placements}
            onAddSticker={addStickerToBoard}
            onSaveStickers={onSaveStickers}
            onUpdateCatalogPosition={(id, x, y) =>
              setPlacements((prev) => prev.map((p) => (p.id === id ? { ...p, x, y } : p)))
            }
            onMoveLocalSticker={onMoveLocalSticker}
          />
        )}
      </div>
    </div>
  );
}
