import type {
  AttemptBatchResponse,
  AttemptInput,
  AuthSession,
  CharactersResponse,
  ChildProfile,
  CurriculumTree,
  GachaPullResponse,
  HandwritingEvaluateResponse,
  HandwritingGuideMode,
  LineReportFrequency,
  LineReportPreviewResponse,
  LineReportRecord,
  LineReportSettingsResponse,
  LoginBonusResponse,
  ParentAnalyticsResponse,
  ParentChildrenResponse,
  PlaySession,
  RealRewardTicket,
  RewardState,
  SessionMode,
  StickerPlacement,
  StrokePoint,
  ThemeId,
} from '../types/api';

async function parseErrorMessage(res: Response): Promise<string> {
  const fallback = `API error (${res.status})`;
  try {
    const errBody = (await res.json()) as { error?: string };
    return errBody.error || fallback;
  } catch {
    return fallback;
  }
}

async function requestJSON<T>(path: string, init?: RequestInit): Promise<T> {
  const res = await fetch(path, {
    credentials: 'include',
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(init?.headers ?? {}),
    },
  });
  if (!res.ok) {
    throw new Error(await parseErrorMessage(res));
  }
  if (res.status === 204) {
    return undefined as T;
  }
  return (await res.json()) as T;
}

export const apiClient = {
  getSession: () => requestJSON<AuthSession>('/api/v1/auth/session'),
  login: (email: string, password: string) =>
    requestJSON<AuthSession>('/api/v1/auth/login', {
      method: 'POST',
      body: JSON.stringify({ email, password }),
    }),
  logout: () => requestJSON<void>('/api/v1/auth/logout', { method: 'POST' }),
  verifyParentPin: (pin: string) =>
    requestJSON<AuthSession>('/api/v1/auth/parent-pin/verify', {
      method: 'POST',
      body: JSON.stringify({ pin }),
    }),
  lockParentPin: () => requestJSON<void>('/api/v1/auth/parent-pin/lock', { method: 'POST' }),

  getCharacters: () => requestJSON<CharactersResponse>('/api/v1/characters'),
  getCurriculumTree: () => requestJSON<CurriculumTree>('/api/v1/curriculum/tree'),

  startSession: (subjectId: string, mode: SessionMode, unitId?: string) =>
    requestJSON<PlaySession>('/api/v1/pdca/sessions', {
      method: 'POST',
      body: JSON.stringify({ subject_id: subjectId, mode, unit_id: unitId }),
    }),

  submitAttemptBatch: (attempts: AttemptInput[]) =>
    requestJSON<AttemptBatchResponse>('/api/v1/pdca/attempts/batch', {
      method: 'POST',
      body: JSON.stringify({ attempts }),
    }),

  evaluateHandwriting: (payload: {
    skill_id: string;
    target_char: string;
    guide_mode: HandwritingGuideMode;
    strokes: StrokePoint[][];
    image_data_url?: string;
  }) =>
    requestJSON<HandwritingEvaluateResponse>('/api/v1/pdca/handwriting/evaluate', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),

  getRewardState: () => requestJSON<RewardState>('/api/v1/rewards/state'),
  claimLoginBonus: () =>
    requestJSON<LoginBonusResponse>('/api/v1/rewards/login-bonus', { method: 'POST' }),
  pullGacha: (useTicket = false) =>
    requestJSON<GachaPullResponse>('/api/v1/rewards/gacha/pull', {
      method: 'POST',
      body: JSON.stringify({ use_ticket: useTicket }),
    }),
  exchangeShard: (itemId: string) =>
    requestJSON<RewardState>('/api/v1/rewards/gacha/exchange', {
      method: 'POST',
      body: JSON.stringify({ item_id: itemId }),
    }),
  updateRewardProfile: (payload: {
    theme_id?: ThemeId;
    equipped_accessories?: string[];
    room_furniture?: string[];
  }) =>
    requestJSON<RewardState>('/api/v1/rewards/profile', {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  saveStickers: (placements: StickerPlacement[]) =>
    requestJSON<RewardState>('/api/v1/rewards/stickers', {
      method: 'PUT',
      body: JSON.stringify({ placements }),
    }),
  markLetterRead: (letterId: string) =>
    requestJSON<RewardState>(`/api/v1/rewards/letters/${encodeURIComponent(letterId)}/read`, {
      method: 'POST',
    }),

  getParentAnalytics: () => requestJSON<ParentAnalyticsResponse>('/api/v1/parent/analytics'),
  listParentChildren: () => requestJSON<ParentChildrenResponse>('/api/v1/parent/children'),
  createChild: (payload: { name: string; theme_id: ThemeId }) =>
    requestJSON<ChildProfile>('/api/v1/parent/children', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateChildName: (childId: string, name: string) =>
    requestJSON<ChildProfile>(`/api/v1/parent/children/${encodeURIComponent(childId)}`, {
      method: 'PATCH',
      body: JSON.stringify({ name }),
    }),
  switchActiveChild: (childId: string) =>
    requestJSON<AuthSession>('/api/v1/auth/active-child', {
      method: 'POST',
      body: JSON.stringify({ child_id: childId }),
    }),
  saveRealTickets: (tickets: RealRewardTicket[]) =>
    requestJSON<RealRewardTicket[]>('/api/v1/parent/rewards/tickets', {
      method: 'PUT',
      body: JSON.stringify({ tickets }),
    }),
  getLineReportPreview: () =>
    requestJSON<LineReportPreviewResponse>('/api/v1/parent/line-report/preview'),
  updateLineReportSettings: (frequency: LineReportFrequency) =>
    requestJSON<LineReportSettingsResponse>('/api/v1/parent/line-report/settings', {
      method: 'PUT',
      body: JSON.stringify({ frequency }),
    }),
  sendTestLineReport: () =>
    requestJSON<LineReportRecord>('/api/v1/parent/line-report/send-test', { method: 'POST' }),
};
