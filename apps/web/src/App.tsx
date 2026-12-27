import { useCallback, useEffect, useRef, useState } from 'react';
import type {
  AuthSession,
  CurriculumTree,
  PlaySession as PlaySessionData,
  RewardState,
  SessionMode,
  StickerPlacement,
  ThemeId,
} from './types/api';
import { apiClient } from './lib/apiClient';
import { flushAttemptQueue } from './lib/offlineQueue';
import {
  listLocalCustomAssets,
  updateLocalStickerPosition,
  type LocalCustomAsset,
} from './lib/customAssets';
import { HomeRoom } from './components/HomeRoom';
import { PlaySession } from './components/PlaySession';
import { GachaAndStickers } from './components/GachaAndStickers';
import { SecretLetters } from './components/SecretLetters';
import { ParentGateModal } from './components/ParentGateModal';
import { ParentDashboard } from './components/ParentDashboard';

type AppView = 'home' | 'play' | 'gacha' | 'letters' | 'parent';

export function App() {
  const [view, setView] = useState<AppView>('home');
  const [session, setSession] = useState<AuthSession | null>(null);
  const [tree, setTree] = useState<CurriculumTree | null>(null);
  const [reward, setReward] = useState<RewardState | null>(null);
  const [activePlay, setActivePlay] = useState<PlaySessionData | null>(null);
  const [localAssets, setLocalAssets] = useState<LocalCustomAsset[]>([]);
  const [showParentGate, setShowParentGate] = useState(false);
  const [error, setError] = useState('');

  const prefetchCacheRef = useRef<Map<string, PlaySessionData>>(new Map());

  const refreshCoreData = useCallback(async () => {
    const sess = await apiClient.getSession();
    setSession(sess);
    if (!sess.authenticated) {
      prefetchCacheRef.current.clear();
      setShowParentGate(true);
      return;
    }
    if (navigator.onLine) {
      await flushAttemptQueue((batch) => apiClient.submitAttemptBatch(batch)).catch(() => 0);
    }
    const [t, r] = await Promise.all([apiClient.getCurriculumTree(), apiClient.getRewardState()]);
    setTree(t);
    setReward(r);

    const firstSub = t.subjects.find((s) => s.enabled);
    if (firstSub && !prefetchCacheRef.current.has(`${firstSub.id}:practice`)) {
      apiClient
        .startSession(firstSub.id, 'practice')
        .then((ps) => {
          prefetchCacheRef.current.set(`${firstSub.id}:practice`, ps);
        })
        .catch(() => undefined);
    }
  }, []);

  useEffect(() => {
    void listLocalCustomAssets().then(setLocalAssets).catch(() => undefined);
    void refreshCoreData().catch((err) => {
      setError(err instanceof Error ? err.message : 'アプリの読み込みに失敗しました');
    });

    const params = new URLSearchParams(window.location.search);
    if (params.get('parent') === '1') {
      setShowParentGate(true);
    }

    const handleOnline = () => {
      void flushAttemptQueue((batch) => apiClient.submitAttemptBatch(batch))
        .then((flushed) => {
          if (flushed > 0) void refreshCoreData();
        })
        .catch(() => undefined);
    };
    window.addEventListener('online', handleOnline);
    return () => window.removeEventListener('online', handleOnline);
  }, [refreshCoreData]);

  const activeCustomMascot = localAssets.find((a) => a.kind === 'mascot' && a.active) ?? null;
  const localStickers = localAssets.filter((a) => a.kind === 'sticker');

  const safeRun = async (fn: () => Promise<void>) => {
    try {
      await fn();
    } catch (err) {
      setError(err instanceof Error ? err.message : 'つうしんに しっぱいしました');
    }
  };

  const handleStartSubject = async (subjectId: string, mode: SessionMode, unitId?: string) => {
    await safeRun(async () => {
      const cacheKey = `${subjectId}:${mode}`;
      const cached = !unitId ? prefetchCacheRef.current.get(cacheKey) : undefined;
      if (cached) {
        prefetchCacheRef.current.delete(cacheKey);
        setActivePlay(cached);
        setView('play');
        return;
      }
      const playData = await apiClient.startSession(subjectId, mode, unitId);
      setActivePlay(playData);
      setView('play');
    });
  };

  const handleSelectTheme = async (themeId: ThemeId) => {
    await safeRun(async () => {
      const updated = await apiClient.updateRewardProfile({ theme_id: themeId });
      setReward(updated);
    });
  };

  const handleClaimLoginBonus = async () => {
    await safeRun(async () => {
      const res = await apiClient.claimLoginBonus();
      setReward(res.state);
    });
  };

  const handleToggleAccessory = async (itemId: string) => {
    if (!reward) return;
    await safeRun(async () => {
      const exists = reward.equipped_accessories.includes(itemId);
      const next = exists
        ? reward.equipped_accessories.filter((id) => id !== itemId)
        : [...reward.equipped_accessories, itemId];
      const updated = await apiClient.updateRewardProfile({ equipped_accessories: next });
      setReward(updated);
    });
  };

  const handleToggleFurniture = async (itemId: string) => {
    if (!reward) return;
    await safeRun(async () => {
      const exists = reward.room_furniture.includes(itemId);
      const next = exists
        ? reward.room_furniture.filter((id) => id !== itemId)
        : [...reward.room_furniture, itemId];
      const updated = await apiClient.updateRewardProfile({ room_furniture: next });
      setReward(updated);
    });
  };

  const handleSaveStickers = async (placements: StickerPlacement[]) => {
    await safeRun(async () => {
      const updated = await apiClient.saveStickers(placements);
      setReward(updated);
    });
  };

  const handleExitParent = async () => {
    await apiClient.lockParentPin().catch(() => undefined);
    setSession((prev) => (prev ? { ...prev, parent_unlocked: false } : prev));
    setView('home');
  };

  if (error) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-pink-50 p-6">
        <div className="fuwa-glass rounded-3xl p-6 max-w-md text-center">
          <p className="font-black text-slate-800 mb-3">{error}</p>
          <button
            type="button"
            onClick={() => {
              setError('');
              void refreshCoreData();
            }}
            className="px-6 py-2.5 rounded-full bg-pink-500 text-white font-black cursor-pointer"
          >
            もういちど ためす
          </button>
        </div>
      </div>
    );
  }

  if (!session || (session.authenticated && (!tree || !reward))) {
    return (
      <div className="min-h-screen flex items-center justify-center bg-gradient-to-br from-sky-100 via-pink-50 to-purple-100">
        <div className="fuwa-glass rounded-3xl px-8 py-6 text-center font-black text-slate-700">
          ✨ ふわスタの おへやを じゅんびちゅう…
        </div>
      </div>
    );
  }

  return (
    <>
      {view === 'parent' && session.parent_unlocked && reward && (
        <ParentDashboard
          childName={session.child_name}
          initialTickets={reward.real_tickets}
          localAssets={localAssets}
          onLocalAssetsChange={setLocalAssets}
          onTicketsSaved={() => void refreshCoreData()}
          onExit={() => void handleExitParent()}
        />
      )}

      {view === 'play' && activePlay && reward && (
        <PlaySession
          session={activePlay}
          themeId={reward.theme_id}
          customMascotUrl={activeCustomMascot?.dataUrl}
          customMascotName={activeCustomMascot?.name}
          equippedAccessories={reward.equipped_accessories}
          catalog={reward.catalog}
          onFinish={() => {
            prefetchCacheRef.current.clear();
            setActivePlay(null);
            setView('home');
            void refreshCoreData();
          }}
          onExit={() => {
            prefetchCacheRef.current.clear();
            setActivePlay(null);
            setView('home');
            void refreshCoreData();
          }}
        />
      )}

      {view === 'gacha' && reward && (
        <GachaAndStickers
          reward={reward}
          localStickers={localStickers}
          customMascotUrl={activeCustomMascot?.dataUrl}
          customMascotName={activeCustomMascot?.name}
          onPullGacha={async (useTicket) => {
            const res = await apiClient.pullGacha(useTicket);
            setReward(res.state);
            return res;
          }}
          onExchangeShard={async (itemId) => {
            const st = await apiClient.exchangeShard(itemId);
            setReward(st);
          }}
          onToggleAccessory={handleToggleAccessory}
          onToggleFurniture={handleToggleFurniture}
          onSaveStickers={handleSaveStickers}
          onMoveLocalSticker={async (assetId, x, y) => {
            const updated = await updateLocalStickerPosition(assetId, x, y);
            setLocalAssets(updated);
          }}
          onBack={() => setView('home')}
        />
      )}

      {view === 'letters' && reward && (
        <SecretLetters
          reward={reward}
          onMarkRead={async (letterId) => {
            const st = await apiClient.markLetterRead(letterId);
            setReward(st);
          }}
          onBack={() => setView('home')}
        />
      )}

      {view === 'home' && tree && reward && (
        <HomeRoom
          childName={session.child_name}
          reward={reward}
          tree={tree}
          customMascotUrl={activeCustomMascot?.dataUrl}
          customMascotName={activeCustomMascot?.name}
          onSelectTheme={(t) => void handleSelectTheme(t)}
          onClaimLoginBonus={() => void handleClaimLoginBonus()}
          onStartSubject={(sub, mode, unit) => void handleStartSubject(sub, mode, unit)}
          onOpenTab={(tab) => setView(tab)}
          onRequestParentGate={() => {
            if (session.parent_unlocked) {
              setView('parent');
            } else {
              setShowParentGate(true);
            }
          }}
        />
      )}

      {showParentGate && (
        <ParentGateModal
          session={session}
          onLogin={async (email, password) => {
            prefetchCacheRef.current.clear();
            const nextSess = await apiClient.login(email, password);
            setSession(nextSess);
            await refreshCoreData();
          }}
          onVerifyPin={async (pin) => {
            const nextSess = await apiClient.verifyParentPin(pin);
            setSession(nextSess);
            setShowParentGate(false);
            setView('parent');
          }}
          onClose={() => {
            if (session.authenticated) setShowParentGate(false);
          }}
        />
      )}
    </>
  );
}
