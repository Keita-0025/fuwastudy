import { useCallback, useEffect, useRef, useState } from 'react';
import { GachaAndStickers } from './components/GachaAndStickers';
import { HomeRoom } from './components/HomeRoom';
import { ParentDashboard } from './components/ParentDashboard';
import { ParentGateModal } from './components/ParentGateModal';
import { PlaySession } from './components/PlaySession';
import { ProfileSelector } from './components/ProfileSelector';
import { SecretLetters } from './components/SecretLetters';
import { pickDefaultAdventureUnitId } from './domain/adventureMap';
import { resolveInitialAppEntry } from './domain/childProfiles';
import { toggleIdInList } from './domain/rewardsAndHome';
import { apiClient } from './lib/apiClient';
import { installAudioUnlock } from './lib/audio';
import {
  type LocalCustomAsset,
  listLocalCustomAssets,
  updateLocalStickerPosition,
} from './lib/customAssets';
import { flushAttemptQueue, listQueuedAttempts } from './lib/offlineQueue';
import {
  clearTabSelectedChildId,
  readTabSelectedChildId,
  writeTabSelectedChildId,
} from './lib/profileSelection';
import type {
  AuthSession,
  ChildProfile,
  CurriculumTree,
  LoginBonusResponse,
  MilestoneAward,
  PlaySession as PlaySessionData,
  RewardState,
  SessionMode,
  StickerPlacement,
  ThemeId,
} from './types/api';

type AppView = 'profile_select' | 'home' | 'play' | 'gacha' | 'letters' | 'parent';
type ParentGateIntent = 'dashboard' | 'add_child';

function buildProfileChildren(session: AuthSession, reward: RewardState | null): ChildProfile[] {
  if (session.children && session.children.length > 0) {
    return session.children;
  }
  const activeId = session.active_child_id || session.child_id;
  if (!activeId) {
    return [];
  }
  return [
    {
      id: activeId,
      family_id: '',
      name: session.child_name,
      theme_id: reward?.theme_id ?? 'sky',
      started_at: '',
      created_at: '',
    },
  ];
}

async function ensureOfflineQueueFlushed() {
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
}

function getActiveChildId(session: AuthSession | null): string {
  if (!session) return '';
  return session.active_child_id || session.child_id;
}

async function prepareInitialEntryState(
  sess: AuthSession,
  activeId: string,
  parentDirectLink: boolean,
): Promise<{
  session: AuthSession;
  view: AppView;
  openParentGate: boolean;
}> {
  const storedTabChildId = readTabSelectedChildId();
  const decision = resolveInitialAppEntry({
    authenticated: sess.authenticated,
    parentUnlocked: sess.parent_unlocked,
    activeChildId: activeId,
    childrenIds: (sess.children ?? []).map((c) => c.id),
    selectedChildIdInTab: storedTabChildId,
    parentDirectLink,
  });
  if (decision.view === 'profile_select' && storedTabChildId) {
    clearTabSelectedChildId();
  }
  let finalSess = sess;
  if (decision.view !== 'parent' && sess.parent_unlocked) {
    await apiClient.lockParentPin().catch(() => undefined);
    finalSess = { ...sess, parent_unlocked: false };
  }
  return {
    session: finalSess,
    view: decision.view,
    openParentGate: decision.openParentGate,
  };
}

function AppErrorScreen({ error, onRetry }: { error: string; onRetry: () => void }) {
  return (
    <div className="min-h-screen flex items-center justify-center bg-pink-50 p-6">
      <div className="fuwa-glass rounded-3xl p-6 max-w-md text-center">
        <p className="font-black text-slate-800 mb-3">{error}</p>
        <button
          type="button"
          onClick={onRetry}
          className="px-6 py-2.5 rounded-full bg-pink-500 text-white font-black cursor-pointer"
        >
          もういちど ためす
        </button>
      </div>
    </div>
  );
}

function AppLoadingScreen() {
  return (
    <div className="min-h-screen flex items-center justify-center bg-gradient-to-br from-sky-100 via-pink-50 to-purple-100">
      <div className="fuwa-glass rounded-3xl px-8 py-6 text-center font-black text-slate-700">
        ✨ ふわスタの おへやを じゅんびちゅう…
      </div>
    </div>
  );
}

export function App() {
  const [view, setView] = useState<AppView>('home');
  const [session, setSession] = useState<AuthSession | null>(null);
  const [tree, setTree] = useState<CurriculumTree | null>(null);
  const [reward, setReward] = useState<RewardState | null>(null);
  const [loginBonusBanner, setLoginBonusBanner] = useState<LoginBonusResponse | null>(null);
  const [recentLearningMilestones, setRecentLearningMilestones] = useState<MilestoneAward[]>([]);
  const [activePlay, setActivePlay] = useState<PlaySessionData | null>(null);
  const [localAssets, setLocalAssets] = useState<LocalCustomAsset[]>([]);
  const [showParentGate, setShowParentGate] = useState(false);
  const [parentGateIntent, setParentGateIntent] = useState<ParentGateIntent>('dashboard');
  const [autoFocusAddChild, setAutoFocusAddChild] = useState(false);
  const [error, setError] = useState('');

  const prefetchCacheRef = useRef<Map<string, PlaySessionData>>(new Map());
  const requestEpochRef = useRef(0);
  const loadedChildIdRef = useRef<string | null>(null);
  const switchingChildRef = useRef(false);
  const hasInitializedViewRef = useRef(false);
  const parentDirectLinkRef = useRef(
    new URLSearchParams(window.location.search).get('parent') === '1',
  );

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

  const ensureParentLocked = useCallback(async (isUnlocked: boolean) => {
    if (!isUnlocked) return;
    await apiClient.lockParentPin().catch(() => undefined);
    setSession((prev) => (prev ? { ...prev, parent_unlocked: false } : prev));
  }, []);

  const resetUnauthenticatedState = useCallback((sess: AuthSession) => {
    clearTabSelectedChildId();
    loadedChildIdRef.current = null;
    prefetchCacheRef.current.clear();
    setSession(sess);
    setLoginBonusBanner(null);
    setRecentLearningMilestones([]);
    setShowParentGate(true);
  }, []);

  const commitLoadedCoreState = useCallback(
    (
      activeId: string,
      sess: AuthSession,
      nextTree: CurriculumTree,
      nextReward: RewardState,
      epoch: number,
      entry: { session: AuthSession; view: AppView; openParentGate: boolean } | null,
    ) => {
      loadedChildIdRef.current = activeId;
      prefetchCacheRef.current.clear();
      setSession(entry ? entry.session : sess);
      setTree(nextTree);
      setReward(nextReward);
      if (entry) {
        setView(entry.view);
        setShowParentGate(entry.openParentGate);
        if (entry.view === 'parent') {
          parentDirectLinkRef.current = false;
        }
        hasInitializedViewRef.current = true;
      }
      if (entry?.view !== 'profile_select') {
        scheduleFirstSubjectPrefetch(activeId, nextTree, epoch);
      }
    },
    [scheduleFirstSubjectPrefetch],
  );

  const refreshCoreData = useCallback(
    async (options?: { resolveEntry?: boolean }) => {
      const epoch = ++requestEpochRef.current;
      const sess = await apiClient.getSession();
      if (epoch !== requestEpochRef.current) return;
      if (!sess.authenticated) {
        resetUnauthenticatedState(sess);
        return;
      }
      if (navigator.onLine) {
        await flushAttemptQueue((batch) => apiClient.submitAttemptBatch(batch)).catch(() => 0);
      }
      const [t, r] = await Promise.all([apiClient.getCurriculumTree(), apiClient.getRewardState()]);
      if (epoch !== requestEpochRef.current) return;
      const activeId = getActiveChildId(sess);
      const entry = options?.resolveEntry
        ? await prepareInitialEntryState(sess, activeId, parentDirectLinkRef.current)
        : null;
      if (epoch !== requestEpochRef.current) return;
      commitLoadedCoreState(activeId, sess, t, r, epoch, entry);
    },
    [commitLoadedCoreState, resetUnauthenticatedState],
  );

  useEffect(() => {
    const cleanupAudioUnlock = installAudioUnlock();
    void listLocalCustomAssets()
      .then(setLocalAssets)
      .catch(() => undefined);
    void refreshCoreData({ resolveEntry: true }).catch((err) => {
      setError(err instanceof Error ? err.message : 'アプリの読み込みに失敗しました');
    });

    const handleOnline = () => {
      void flushAttemptQueue((batch) => apiClient.submitAttemptBatch(batch))
        .then((flushed) => {
          if (flushed > 0) void refreshCoreData();
        })
        .catch(() => undefined);
    };
    window.addEventListener('online', handleOnline);
    return () => {
      cleanupAudioUnlock();
      window.removeEventListener('online', handleOnline);
    };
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
      const childKey = session?.active_child_id || session?.child_id || '';
      const cacheKey = `${childKey}:${subjectId}:${mode}:${unitId ?? ''}`;
      const cached = prefetchCacheRef.current.get(cacheKey);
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

  const loadActiveChildData = async (childId: string, epoch: number): Promise<boolean> => {
    const [nextTree, nextReward] = await Promise.all([
      apiClient.getCurriculumTree(),
      apiClient.getRewardState(),
    ]);
    if (epoch !== requestEpochRef.current) return false;
    loadedChildIdRef.current = childId;
    setTree(nextTree);
    setReward(nextReward);
    scheduleFirstSubjectPrefetch(childId, nextTree, epoch);
    return true;
  };

  const handleSwitchChild = async (childId: string): Promise<boolean> => {
    await ensureOfflineQueueFlushed();
    const epoch = ++requestEpochRef.current;
    prefetchCacheRef.current.clear();
    const nextSess = await apiClient.switchActiveChild(childId);
    const nextActiveId = nextSess.active_child_id || nextSess.child_id;
    try {
      const committed = await loadActiveChildData(nextActiveId, epoch);
      if (!committed) return false;
      setSession(nextSess);
      setLoginBonusBanner(null);
      setRecentLearningMilestones([]);
      return true;
    } catch (err) {
      if (epoch === requestEpochRef.current) {
        loadedChildIdRef.current = null;
        setSession(nextSess);
        setLoginBonusBanner(null);
        setRecentLearningMilestones([]);
      }
      throw err;
    }
  };

  const handleSelectProfileChild = async (childId: string) => {
    if (switchingChildRef.current || !session) return;
    const activeId = getActiveChildId(session);
    if (childId === activeId && tree && reward && loadedChildIdRef.current === childId) {
      writeTabSelectedChildId(childId);
      scheduleFirstSubjectPrefetch(childId, tree, requestEpochRef.current);
      setView('home');
      return;
    }
    switchingChildRef.current = true;
    try {
      let committed = false;
      if (childId === activeId) {
        const epoch = ++requestEpochRef.current;
        committed = await loadActiveChildData(childId, epoch);
      } else {
        committed = await handleSwitchChild(childId);
      }
      if (!committed) return;
      writeTabSelectedChildId(childId);
      setView('home');
    } finally {
      switchingChildRef.current = false;
    }
  };

  const handleOpenProfileSelector = async () => {
    clearTabSelectedChildId();
    await ensureParentLocked(Boolean(session?.parent_unlocked));
    setView('profile_select');
  };

  const handleRequestParentFromProfileSelector = async (intent: ParentGateIntent) => {
    await ensureParentLocked(Boolean(session?.parent_unlocked));
    setParentGateIntent(intent);
    setShowParentGate(true);
  };

  const handleCreateChild = async (name: string, themeId: ThemeId) => {
    await apiClient.createChild({ name, theme_id: themeId });
    await refreshCoreData();
  };

  const handleExitParent = async () => {
    await apiClient.lockParentPin().catch(() => undefined);
    clearTabSelectedChildId();
    setAutoFocusAddChild(false);
    setSession((prev) => (prev ? { ...prev, parent_unlocked: false } : prev));
    setView('profile_select');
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
      <AppErrorScreen
        error={error}
        onRetry={() => {
          setError('');
          void refreshCoreData({ resolveEntry: !hasInitializedViewRef.current });
        }}
      />
    );
  }

  const waitingForChildData =
    Boolean(session?.authenticated) && view !== 'profile_select' && (!tree || !reward);

  if (!session || waitingForChildData) {
    return <AppLoadingScreen />;
  }

  const activeChildId = getActiveChildId(session);

  return (
    <>
      {view === 'profile_select' && session.authenticated && (
        <ProfileSelector
          childrenList={buildProfileChildren(session, reward)}
          onSelectChild={handleSelectProfileChild}
          onOpenParentDashboard={() => handleRequestParentFromProfileSelector('dashboard')}
          onRequestAddChild={() => handleRequestParentFromProfileSelector('add_child')}
        />
      )}

      {view === 'parent' && session.parent_unlocked && reward && (
        <ParentDashboard
          childName={session.child_name}
          activeChildId={activeChildId}
          childrenList={session.children ?? []}
          timezone={session.timezone}
          dayRolloverHour={session.day_rollover_hour}
          reward={reward}
          initialTickets={reward.real_tickets}
          localAssets={localAssets}
          autoFocusAddChild={autoFocusAddChild}
          onLocalAssetsChange={setLocalAssets}
          onSwitchChild={async (childId) => {
            await handleSwitchChild(childId);
          }}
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
          key={activeChildId}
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
          onSelectTheme={(t) => void handleSelectTheme(t)}
          onClaimLoginBonus={() => void handleClaimLoginBonus()}
          onStartSubject={(sub, mode, unit) => void handleStartSubject(sub, mode, unit)}
          onOpenTab={(tab) => setView(tab)}
          onOpenProfileSelector={() => void handleOpenProfileSelector()}
        />
      )}

      {showParentGate && (
        <ParentGateModal
          session={session}
          onLogin={async (email, password) => {
            clearTabSelectedChildId();
            loadedChildIdRef.current = null;
            prefetchCacheRef.current.clear();
            setLoginBonusBanner(null);
            setRecentLearningMilestones([]);
            const nextSess = await apiClient.login(email, password);
            setSession(nextSess);
            await refreshCoreData({ resolveEntry: true });
          }}
          onVerifyPin={async (pin) => {
            const nextSess = await apiClient.verifyParentPin(pin);
            const nextActiveId = getActiveChildId(nextSess);
            if (loadedChildIdRef.current !== nextActiveId || !tree || !reward) {
              const epoch = ++requestEpochRef.current;
              const committed = await loadActiveChildData(nextActiveId, epoch);
              if (!committed) return;
            }
            const shouldFocusAdd = parentGateIntent === 'add_child';
            parentDirectLinkRef.current = false;
            setSession(nextSess);
            setParentGateIntent('dashboard');
            setAutoFocusAddChild(shouldFocusAdd);
            setShowParentGate(false);
            setView('parent');
          }}
          onClose={() => {
            if (session.authenticated) {
              parentDirectLinkRef.current = false;
              setParentGateIntent('dashboard');
              setShowParentGate(false);
            }
          }}
        />
      )}
    </>
  );
}
