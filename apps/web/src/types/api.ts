export type ThemeId = 'sky' | 'pink' | 'lavender';

export type MasteryState =
  'new' | 'practicing' | 'provisional' | 'revenge_needed' | 'crown_ready' | 'mastered';

export type SessionMode = 'practice' | 'crown_test' | 'revenge' | 'surprise_mastery';

export type HandwritingGuideMode = 'trace' | 'faint' | 'blank';

export interface ChildProfile {
  id: string;
  family_id: string;
  name: string;
  theme_id: ThemeId;
  started_at: string;
  created_at: string;
}

export interface ParentChildrenResponse {
  children: ChildProfile[];
  active_child_id: string;
}

export interface AuthSession {
  authenticated: boolean;
  parent_unlocked: boolean;
  child_id: string;
  child_name: string;
  active_child_id: string;
  timezone: string;
  day_rollover_hour: number;
  children: ChildProfile[];
  family_email: string;
  dev_mode: boolean;
}

export interface CharacterSpec {
  id: string;
  theme_id: ThemeId;
  name: string;
  subtitle: string;
  image_url: string;
  accent_color: string;
  voice_preset: string;
  expressions: string[];
}

export interface CustomSkinMeta {
  storage_scope: 'device_indexeddb_only';
  server_upload_allowed: false;
  max_size_bytes: number;
  accepted_mime_types: string[];
  anchor_slots: string[];
}

export interface CharactersResponse {
  characters: CharacterSpec[];
  custom_skin_meta: CustomSkinMeta;
}

export interface SubjectPlugin {
  id: string;
  name: string;
  icon: string;
  layer_default: 1 | 2 | 3;
  wave: number;
  enabled: boolean;
  color: string;
}

export type StageStatus = 'locked' | 'active' | 'boss_ready' | 'cleared' | 'mastered';

export interface UnitBlock {
  id: string;
  subject_id: string;
  title: string;
  order: number;
  skill_ids: string[];
  crown_test_ready: boolean;
  unlocked: boolean;
  boss_cleared: boolean;
  cleared_count: number;
  mastered_count: number;
  total_count: number;
  stage_status: StageStatus;
}

export interface SkillNode {
  id: string;
  subject_id: string;
  layer: 1 | 2 | 3;
  unit_id: string;
  title: string;
  label: string;
  target_char: string;
  grade_wave: number;
  prerequisite_ids: string[];
  confusion_peers: string[];
  mastery_state: MasteryState;
  practice_cleared: boolean;
  self_mastered: boolean;
  due_for_delayed_mastery: boolean;
}

export interface CurriculumTree {
  subjects: SubjectPlugin[];
  units: UnitBlock[];
  skills: SkillNode[];
  intro_gear_active: boolean;
}

export interface QuestionOption {
  id: string;
  label: string;
  emoji?: string;
  speak_text?: string;
}

export interface DiscoveryConfig {
  type: 'math_ten_box' | 'hiragana_overlay' | 'clock_room' | 'sentence_blocks';
  prompt: string;
  data: Record<string, unknown>;
}

export interface QuestionItem {
  id: string;
  skill_id: string;
  subject_id: string;
  layer: 1 | 2 | 3;
  format:
    | 'choice'
    | 'audio_choice'
    | 'handwriting'
    | 'clock_read'
    | 'sentence_picture'
    | 'thinking_choice';
  prompt: string;
  speak_text: string;
  speak_lang: 'ja-JP' | 'en-US';
  audio_url?: string;
  audio_off: boolean;
  allow_audio_read: boolean;
  target_response_ms: number;
  visual_emoji?: string;
  clock_hour?: number;
  clock_minute?: number;
  handwriting_char?: string;
  handwriting_guide?: HandwritingGuideMode;
  expected_strokes?: number;
  options: QuestionOption[];
  answer_id: string;
  role: string;
  difficulty_tag?: string;
  confusion_pair_key?: string;
  discovery?: DiscoveryConfig;
}

export interface PlaySession {
  session_id: string;
  subject_id: string;
  unit_id?: string;
  mode: SessionMode;
  intro_gear_active: boolean;
  no_hint: boolean;
  questions: QuestionItem[];
}

export interface AttemptInput {
  client_event_id: string;
  session_id: string;
  question_id: string;
  skill_id: string;
  subject_id: string;
  mode: SessionMode;
  selected_id: string;
  expected_id: string;
  is_correct: boolean;
  response_ms: number;
  used_hint: boolean;
  discovery_completed: boolean;
  handwriting_id?: string;
  difficulty_tag?: string;
  answered_at: string;
}

export interface AttemptOutcome {
  client_event_id: string;
  skill_id: string;
  accepted: boolean;
  ignored_rapid_tap: boolean;
  needs_discovery: boolean;
  graceful_retreat: boolean;
  mastery_state: MasteryState;
  stones_awarded: number;
  message: string;
}

export type MilestoneCategory =
  'login_total' | 'mastered_skills' | 'crown_tests' | 'revenge_successes';

export interface MilestoneAward {
  id: string;
  category: MilestoneCategory;
  title: string;
  target: number;
  stones_awarded: number;
  ticket_awarded: number;
}

export interface LearningMilestoneView {
  id: string;
  category: 'mastered_skills' | 'crown_tests' | 'revenge_successes';
  title: string;
  target: number;
  current: number;
  stones_reward: number;
  claimed: boolean;
}

export interface AttemptBatchResponse {
  outcomes: AttemptOutcome[];
  total_stones_awarded: number;
  practice_stones_capped: boolean;
  daily_practice_stones_earned: number;
  daily_practice_stones_limit: number;
  milestone_awards: MilestoneAward[];
  wallet_stones: number;
  unlocked_letter_ids: string[];
}

export interface StrokePoint {
  x: number;
  y: number;
}

export interface HandwritingEvaluateResponse {
  handwriting_id: string;
  passed: boolean;
  score: number;
  stroke_count_ok: boolean;
  direction_ok: boolean;
  start_end_ok: boolean;
  mirror_detected: boolean;
  feedback: string;
  image_url: string;
}

export interface GachaItem {
  id: string;
  name: string;
  rarity: 1 | 2 | 3;
  category: 'sticker' | 'accessory' | 'furniture' | 'mascot_theme';
  slot?: string;
  emoji: string;
  description: string;
  shard_cost: number;
}

export interface StickerPlacement {
  id: string;
  item_id: string;
  x: number;
  y: number;
  scale: number;
  rotation: number;
}

export interface SecretLetterView {
  id: string;
  sender_type: 'character' | 'papa' | 'mama';
  sender_name: string;
  title: string;
  body: string;
  rare_envelope: boolean;
  unlocked: boolean;
  read: boolean;
  required_chars: string[];
}

export interface RealRewardTicket {
  id: string;
  title: string;
  required_crowns: number;
  current_crowns: number;
  redeemed: boolean;
}

export interface RewardState {
  stones: number;
  shards: number;
  gacha_tickets: number;
  pity_counter: number;
  login_streak: number;
  total_login_days: number;
  max_login_streak: number;
  claimed_today: boolean;
  claimed_login_milestones: string[];
  claimed_learning_milestones: string[];
  learning_milestones: LearningMilestoneView[];
  daily_practice_stones_earned: number;
  daily_practice_stones_limit: number;
  theme_id: ThemeId;
  equipped_accessories: string[];
  room_furniture: string[];
  owned_item_ids: string[];
  catalog: GachaItem[];
  sticker_placements: StickerPlacement[];
  letters: SecretLetterView[];
  real_tickets: RealRewardTicket[];
}

export interface LoginBonusResponse {
  already_claimed: boolean;
  welcome_back: boolean;
  stones_awarded: number;
  base_stones_awarded: number;
  weekly_bonus_stones: number;
  weekly_bonus_awarded: boolean;
  ticket_awarded: boolean;
  tickets_awarded: number;
  login_streak: number;
  total_login_days: number;
  max_login_streak: number;
  login_milestones_awarded: MilestoneAward[];
  state: RewardState;
}

export interface GachaPullResponse {
  item: GachaItem;
  is_duplicate: boolean;
  shards_awarded: number;
  pity_triggered: boolean;
  state: RewardState;
}

export interface ParentAnalyticsResponse {
  layer_heatmap: Array<{
    layer: number;
    name: string;
    total_skills: number;
    practice_cleared: number;
    self_mastered: number;
    accuracy_pct: number;
    avg_response_ms: number;
  }>;
  skill_stats: Array<{
    skill_id: string;
    subject_id: string;
    layer: number;
    label: string;
    attempts: number;
    accuracy_pct: number;
    avg_response_ms: number;
    status: 'automated' | 'hesitant' | 'unmastered';
    practice_cleared: boolean;
    self_mastered: boolean;
  }>;
  latency_gaps: Array<{
    subject_id: string;
    title: string;
    fast_label: string;
    fast_ms: number;
    slow_label: string;
    slow_ms: number;
    ratio: number;
    insight: string;
  }>;
  confusion_pairs: Array<{
    subject_id: string;
    expected: string;
    confused_with: string;
    count: number;
  }>;
  pdca_history: Array<{
    id: string;
    skill_id: string;
    skill_label: string;
    stumbled_at: string;
    discovery_type: string;
    revenge_passed: boolean;
    mastered_at: string;
  }>;
  handwriting_gallery: Array<{
    id: string;
    skill_id: string;
    target_char: string;
    score: number;
    passed: boolean;
    image_url: string;
    created_at: string;
  }>;
  two_month_goals: Array<{
    id: string;
    label: string;
    current: number;
    target: number;
    percent: number;
  }>;
}

export type LineReportFrequency = 'daily' | 'weekdays' | 'weekly' | 'off';

export interface LineReportSettingsResponse {
  frequency: LineReportFrequency;
}

export interface LineReportRecord {
  id: string;
  child_id: string;
  date: string;
  trigger_source: 'manual' | 'scheduled';
  delivery_mode: string;
  status: string;
  highlights: string;
  best_handwriting_url: string;
  best_handwriting_char: string;
  trying_now: string;
  parent_url: string;
  message_text: string;
  created_at: string;
}

export interface LineReportPreviewResponse {
  frequency: LineReportFrequency;
  preview: LineReportRecord;
  history: LineReportRecord[];
}
