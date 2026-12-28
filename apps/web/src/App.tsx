import { useCallback, useEffect, useRef, useState } from 'react';
import { GachaAndStickers } from './components/GachaAndStickers';
import { HomeRoom } from './components/HomeRoom';
import { ParentDashboard } from './components/ParentDashboard';
import { ParentGateModal } from './components/ParentGateModal';
import { PlaySession } from './components/PlaySession';
import { SecretLetters } from './components/SecretLetters';
import { pickDefaultAdventureUnitId } from './domain/adventureMap';
import type { AudioPreferences, JapaneseVoiceId } from './domain/audioVoice';
import { resolveBgmScene } from './domain/bgmScore';
import { isQuestionAudioDisabled, shouldStartInDiscovery } from './domain/pdcaSession';
import { toggleIdInList } from './domain/rewardsAndHome';
import { apiClient } from './lib/apiClient';
import { installAudioUnlock, preloadAudioManifest } from './lib/audio';
import {
  loadAudioPreferences,
  subscribeAudioPreferences,
  updateAudioPreferences,
} from './lib/audioPreferences';
import { installBgmLifecycle, syncBgmState } from './lib/bgm';
import {
  type LocalCustomAsset,
  listLocalCustomAssets,
  updateLocalStickerPosition,
} from './lib/customAssets';
import { flushAttemptQueue, listQueuedAttempts } from './lib/offlineQueue';
import type {
  AuthSession,
  CurriculumTree,
  LoginBonusResponse,
  MilestoneAward,
  PlaySession as PlaySessionData,
  RewardState,
  SessionMode,
  StickerPlacement,
  ThemeId,
} from './types/api';

type AppView = 'home' | 'play' | 'gacha' | 'letters' | 'parent';

function isInitialPlayQuestionSilent(playData: PlaySessionData): boolean {
  const first = playData.questions[0];
  if (!first) return false;
  if (shouldStartInDiscovery(playData.mode, Boolean(first.discovery))) {
    return false;
  }
  return isQuestionAudioDisabled(first);
}

export function App() {
  const [view, setView] = useState<AppView>('home');
  const [session, setSession] = useState<AuthSession | null>(null);
  const [tree, setTree] = useState<CurriculumTree | null>(null);
  const [reward, setReward] = useState<RewardState | null>(null);
  const [loginBonusBanner, setLoginBonusBanner] = useState<LoginBonusResponse | null>(null);
  const [recentLearningMilestones, setRecentLearningMilestones] = useState<MilestoneAward[]>([]);
  const [activePlay, setActivePlay] = useState<PlaySessionData | null>(null);
  const [playAudioOff, setPlayAudioOff] = useState(false);
  const [audioPrefs, setAudioPrefs] = useState<AudioPreferences>(() => loadAudioPreferences());
  const [localAssets, setLocalAssets] = useState<LocalCustomAsset[]>([]);
  const [showParentGate, setShowParentGate] = useState(false);
  const [error, setError] = useState('');

  const prefetchCacheRef = useRef<Map<string, PlaySessionData>>(new Map());
  const requestEpochRef = useRef(0);

  const scheduleFirstSubjectPrefetch = useCallback(
    (activeChildId: string, nextTree: CurriculumTree, epoch: number) => {
      const firstSub = nextTree.subjects.find((s) => s.enabled);
      if (!firstSub) return;
      const firstSubUnits = nextTree.units.filter((u) => u.subject_id === firstSub.id);
      const defaultUnitId = pickDefaultAdventureUnitId(firstSubUnits);
      const cacheKey = `${activeChildId}:${firstSub.id}:practice:${defaultUnitId ?? ''}`;
      if (prefetchCacheRef.current.has(cacheKey)) return;
      apiClient
        .startSession(firstSub.id, 'practice', defaultUnitId)
        .then((ps) => {
          if (epoch === requestEpochRef.current) {
            prefetchCacheRef.current.set(cacheKey, ps);
          }
        })
        .catch(() => undefined);
    },
    [],
  );

  const refreshCoreData = useCallback(async () => {
    const epoch = ++requestEpochRef.current;
    const sess = await apiClient.getSession();
    if (epoch !== requestEpochRef.current) return;
    setSession(sess);
    if (!sess.authenticated) {
      prefetchCacheRef.current.clear();
      setLoginBonusBanner(null);
      setRecentLearningMilestones([]);
      setShowParentGate(true);
      return;
    }
    if (navigator.onLine) {
      await flushAttemptQueue((batch) => apiClient.submitAttemptBatch(batch)).catch(() => 0);
    }
    const [t, r] = await Promise.all([apiClient.getCurriculumTree(), apiClient.getRewardState()]);
    if (epoch !== requestEpochRef.current) return;
    prefetchCacheRef.current.clear();
    setTree(t);
    setReward(r);
    scheduleFirstSubjectPrefetch(sess.active_child_id || sess.child_id, t, epoch);
  }, [scheduleFirstSubjectPrefetch]);

  useEffect(() => {
    const cleanupAudioUnlock = installAudioUnlock();
    const cleanupBgmLifecycle = installBgmLifecycle();
    const unsubAudioPrefs = subscribeAudioPreferences(setAudioPrefs);
    void preloadAudioManifest();
    void listLocalCustomAssets()
      .then(setLocalAssets)
      .catch(() => undefined);
    void refreshCoreData().catch((err) => {
      setError(err instanceof Error ? err.message : 'アプリの読み込みに失敗しました');
    });

    const params = new URLSearchParams(window.location.search);
    if (params.get('parent') === '1') {
      setShowParentGate(true);
    }

    const handleOnline = () => {
      void preloadAudioManifest();
      void flushAttemptQueue((batch) => apiClient.submitAttemptBatch(batch))
        .then((flushed) => {
          if (flushed > 0) void refreshCoreData();
        })
        .catch(() => undefined);
    };
    window.addEventListener('online', handleOnline);
    return () => {
      cleanupAudioUnlock();
      cleanupBgmLifecycle();
      unsubAudioPrefs();
      window.removeEventListener('online', handleOnline);
    };
  }, [refreshCoreData]);

  useEffect(() => {
    const scene = session?.authenticated ? resolveBgmScene(view, activePlay?.mode) : null;
    syncBgmState({
      enabled: audioPrefs.bgmEnabled,
      scene,
      audioOff: view === 'play' && playAudioOff,
    });
  }, [session?.authenticated, audioPrefs.bgmEnabled, view, activePlay?.mode, playAudioOff]);

  const handleUpdateAudioPrefs = useCallback((patch: Partial<AudioPreferences>) => {
    setAudioPrefs(updateAudioPreferences(patch));
  }, []);

  const handleSelectVoice = useCallback((jaVoice: JapaneseVoiceId) => {
    setAudioPrefs(updateAudioPreferences({ jaVoice }));
  }, []);

  const handleToggleBgm = useCallback(() => {
    const current = loadAudioPreferences();
    setAudioPrefs(updateAudioPreferences({ bgmEnabled: !current.bgmEnabled }));
  }, []);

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
      const childKey = session?.active_child_id || session?.child_id || '';
      const cacheKey = `${childKey}:${subjectId}:${mode}:${unitId ?? ''}`;
      const cached = prefetchCacheRef.current.get(cacheKey);
      if (cached) {
        prefetchCacheRef.current.delete(cacheKey);
        setPlayAudioOff(isInitialPlayQuestionSilent(cached));
        setActivePlay(cached);
        setView('play');
        return;
      }
      const playData = await apiClient.startSession(subjectId, mode, unitId);
      setPlayAudioOff(isInitialPlayQuestionSilent(playData));
      setActivePlay(playData);
      setView('play');
    });
  };

  const handleSelectTheme = async (themeId: ThemeId) => {
    await safeRun(async () => {
      const updated = await apiClient.updateRewardProfile({ theme_id: themeId });
      setReward(updated);
      setSession((prev) => {
        if (!prev) return prev;
        const activeId = prev.active_child_id || prev.child_id;
        return {
          ...prev,
          children: (prev.children ?? []).map((child) =>
            child.id === activeId ? { ...child, theme_id: themeId } : child,
          ),
        };
      });
    });
  };

  const handleClaimLoginBonus = async () => {
    await safeRun(async () => {
      const res = await apiClient.claimLoginBonus();
      setReward(res.state);
      if (!res.already_claimed) {
        setLoginBonusBanner(res);
      }
    });
  };

  const handleToggleAccessory = async (itemId: string) => {
    if (!reward) return;
    await safeRun(async () => {
      const next = toggleIdInList(reward.equipped_accessories, itemId);
      const updated = await apiClient.updateRewardProfile({ equipped_accessories: next });
      setReward(updated);
    });
  };

  const handleToggleFurniture = async (itemId: string) => {
    if (!reward) return;
    await safeRun(async () => {
      const next = toggleIdInList(reward.room_furniture, itemId);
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

  const ensureOfflineQueueFlushed = async () => {
    const pending = await listQueuedAttempts();
    if (pending.length === 0) return;
    if (!navigator.onLine) {
      throw new Error(
        '未送信の学習記録があります。オンラインに戻ってからお子さまを切り替えてください',
      );
    }
    await flushAttemptQueue((batch) => apiClient.submitAttemptBatch(batch));
    const remaining = await listQueuedAttempts();
    if (remaining.length > 0) {
      throw new Error('未送信の学習記録の送信が完了していないため、切り替えを中止しました');
    }
  };

  const handleSwitchChild = async (childId: string) => {
    await ensureOfflineQueueFlushed();
    const epoch = ++requestEpochRef.current;
    prefetchCacheRef.current.clear();
    const nextSess = await apiClient.switchActiveChild(childId);
    try {
      const [nextTree, nextReward] = await Promise.all([
        apiClient.getCurriculumTree(),
        apiClient.getRewardState(),
      ]);
      if (epoch !== requestEpochRef.current) return;
      setSession(nextSess);
      setTree(nextTree);
      setReward(nextReward);
      setLoginBonusBanner(null);
      setRecentLearningMilestones([]);
      scheduleFirstSubjectPrefetch(nextSess.active_child_id || nextSess.child_id, nextTree, epoch);
    } catch (err) {
      if (epoch === requestEpochRef.current) {
        setSession(nextSess);
        setLoginBonusBanner(null);
        setRecentLearningMilestones([]);
      }
      throw err;
    }
  };

  const handleCreateChild = async (name: string, themeId: ThemeId) => {
    await apiClient.createChild({ name, theme_id: themeId });
    await refreshCoreData();
  };

  const handleExitParent = async () => {
    await apiClient.lockParentPin().catch(() => undefined);
    setSession((prev) => (prev ? { ...prev, parent_unlocked: false } : prev));
    setView('home');
  };

  const handleClosePlaySession = (milestoneAwards?: MilestoneAward[]) => {
    prefetchCacheRef.current.clear();
    setActivePlay(null);
    setView('home');
    if (milestoneAwards && milestoneAwards.length > 0) {
      setRecentLearningMilestones(milestoneAwards);
    }
    void refreshCoreData();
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
          activeChildId={session.active_child_id || session.child_id}
          childrenList={session.children ?? []}
          timezone={session.timezone}
          dayRolloverHour={session.day_rollover_hour}
          reward={reward}
          initialTickets={reward.real_tickets}
          localAssets={localAssets}
          audioPrefs={audioPrefs}
          onUpdateAudioPrefs={handleUpdateAudioPrefs}
          onLocalAssetsChange={setLocalAssets}
          onSwitchChild={handleSwitchChild}
          onCreateChild={handleCreateChild}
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
          dailyPracticeStonesEarned={reward.daily_practice_stones_earned}
          dailyPracticeStonesLimit={reward.daily_practice_stones_limit}
          bgmEnabled={audioPrefs.bgmEnabled}
          onToggleBgm={handleToggleBgm}
          onQuestionAudioOffChange={setPlayAudioOff}
          onFinish={(summary) => handleClosePlaySession(summary.milestoneAwards)}
          onExit={(awards) => handleClosePlaySession(awards)}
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
          key={session.active_child_id || session.child_id}
          childName={session.child_name}
          reward={reward}
          tree={tree}
          loginBonusBanner={loginBonusBanner}
          recentLearningMilestones={recentLearningMilestones}
          onDismissBanner={() => {
            setLoginBonusBanner(null);
            setRecentLearningMilestones([]);
          }}
          customMascotUrl={activeCustomMascot?.dataUrl}
          customMascotName={activeCustomMascot?.name}
          audioPrefs={audioPrefs}
          onSelectVoice={handleSelectVoice}
          onToggleBgm={handleToggleBgm}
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
            setLoginBonusBanner(null);
            setRecentLearningMilestones([]);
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
