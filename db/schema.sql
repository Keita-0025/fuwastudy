CREATE TABLE families (
  id TEXT PRIMARY KEY,
  email TEXT NOT NULL UNIQUE,
  password_hash TEXT NOT NULL,
  parent_pin_hash TEXT NOT NULL,
  child_id TEXT NOT NULL UNIQUE,
  child_name TEXT NOT NULL,
  timezone TEXT NOT NULL DEFAULT 'Asia/Tokyo',
  day_rollover_hour INTEGER NOT NULL DEFAULT 4,
  line_report_frequency TEXT NOT NULL DEFAULT 'daily',
  started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE children (
  id TEXT PRIMARY KEY,
  family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
  name TEXT NOT NULL,
  theme_id TEXT NOT NULL DEFAULT 'sky',
  started_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_children_family ON children (family_id, created_at);

CREATE TABLE family_sessions (
  token_hash TEXT PRIMARY KEY,
  family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
  active_child_id TEXT NOT NULL DEFAULT '',
  parent_unlocked_until TIMESTAMPTZ,
  expires_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE skill_progress (
  child_id TEXT NOT NULL,
  skill_id TEXT NOT NULL,
  subject_id TEXT NOT NULL,
  mastery_state TEXT NOT NULL,
  practice_cleared BOOLEAN NOT NULL DEFAULT FALSE,
  self_mastered BOOLEAN NOT NULL DEFAULT FALSE,
  consecutive_misses INTEGER NOT NULL DEFAULT 0,
  next_review_at TIMESTAMPTZ,
  last_practiced_at TIMESTAMPTZ,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (child_id, skill_id)
);

CREATE INDEX idx_skill_progress_subject ON skill_progress (child_id, subject_id);

CREATE TABLE attempt_logs (
  id TEXT PRIMARY KEY,
  client_event_id TEXT NOT NULL,
  child_id TEXT NOT NULL,
  session_id TEXT NOT NULL,
  question_id TEXT NOT NULL,
  skill_id TEXT NOT NULL,
  subject_id TEXT NOT NULL,
  mode TEXT NOT NULL,
  selected_id TEXT NOT NULL,
  expected_id TEXT NOT NULL,
  is_correct BOOLEAN NOT NULL,
  response_ms INTEGER NOT NULL,
  used_hint BOOLEAN NOT NULL DEFAULT FALSE,
  ignored_rapid_tap BOOLEAN NOT NULL DEFAULT FALSE,
  discovery_completed BOOLEAN NOT NULL DEFAULT FALSE,
  difficulty_tag TEXT NOT NULL DEFAULT '',
  handwriting_id TEXT NOT NULL DEFAULT '',
  answered_at TIMESTAMPTZ NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  UNIQUE (child_id, client_event_id)
);

CREATE INDEX idx_attempt_logs_child_skill ON attempt_logs (child_id, skill_id, answered_at DESC);

CREATE TABLE pdca_cycles (
  id TEXT PRIMARY KEY,
  child_id TEXT NOT NULL,
  skill_id TEXT NOT NULL,
  discovery_type TEXT NOT NULL,
  stumbled_at TIMESTAMPTZ NOT NULL,
  discovery_completed_at TIMESTAMPTZ,
  revenge_passed BOOLEAN NOT NULL DEFAULT FALSE,
  revenge_passed_at TIMESTAMPTZ,
  mastered_at TIMESTAMPTZ
);

CREATE INDEX idx_pdca_cycles_child ON pdca_cycles (child_id, stumbled_at DESC);

CREATE TABLE handwriting_records (
  id TEXT PRIMARY KEY,
  child_id TEXT NOT NULL,
  skill_id TEXT NOT NULL,
  target_char TEXT NOT NULL,
  guide_mode TEXT NOT NULL,
  score INTEGER NOT NULL,
  passed BOOLEAN NOT NULL,
  mirror_detected BOOLEAN NOT NULL DEFAULT FALSE,
  strokes_json JSONB NOT NULL,
  storage_key TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_handwriting_child ON handwriting_records (child_id, created_at DESC);

CREATE TABLE reward_wallets (
  child_id TEXT PRIMARY KEY,
  stones INTEGER NOT NULL DEFAULT 0,
  shards INTEGER NOT NULL DEFAULT 0,
  gacha_tickets INTEGER NOT NULL DEFAULT 0,
  pity_counter INTEGER NOT NULL DEFAULT 0,
  login_streak INTEGER NOT NULL DEFAULT 0,
  total_login_days INTEGER NOT NULL DEFAULT 0,
  max_login_streak INTEGER NOT NULL DEFAULT 0,
  last_login_date DATE,
  claimed_login_milestones_json JSONB NOT NULL DEFAULT '[]'::jsonb,
  claimed_learning_milestones_json JSONB NOT NULL DEFAULT '[]'::jsonb,
  daily_practice_stones_date TEXT NOT NULL DEFAULT '',
  daily_practice_stones_earned INTEGER NOT NULL DEFAULT 0,
  theme_id TEXT NOT NULL DEFAULT 'sky',
  equipped_accessories_json JSONB NOT NULL DEFAULT '[]'::jsonb,
  room_furniture_json JSONB NOT NULL DEFAULT '[]'::jsonb,
  owned_item_ids_json JSONB NOT NULL DEFAULT '[]'::jsonb,
  sticker_placements_json JSONB NOT NULL DEFAULT '[]'::jsonb,
  read_letter_ids_json JSONB NOT NULL DEFAULT '[]'::jsonb,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE real_reward_tickets (
  id TEXT NOT NULL,
  child_id TEXT NOT NULL,
  title TEXT NOT NULL,
  required_crowns INTEGER NOT NULL,
  redeemed BOOLEAN NOT NULL DEFAULT FALSE,
  sort_order INTEGER NOT NULL DEFAULT 0,
  updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  PRIMARY KEY (child_id, id)
);

CREATE INDEX idx_real_reward_tickets_child ON real_reward_tickets (child_id, sort_order);

CREATE TABLE line_reports (
  id TEXT PRIMARY KEY,
  family_id TEXT NOT NULL REFERENCES families(id) ON DELETE CASCADE,
  child_id TEXT NOT NULL DEFAULT '',
  report_date DATE NOT NULL,
  trigger_source TEXT NOT NULL DEFAULT 'manual',
  retry_key TEXT NOT NULL DEFAULT '',
  delivery_mode TEXT NOT NULL,
  status TEXT NOT NULL,
  highlights TEXT NOT NULL,
  best_handwriting_url TEXT NOT NULL DEFAULT '',
  best_handwriting_char TEXT NOT NULL DEFAULT '',
  trying_now TEXT NOT NULL,
  parent_url TEXT NOT NULL,
  message_text TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX idx_line_reports_family_date ON line_reports (family_id, report_date DESC);

CREATE UNIQUE INDEX idx_line_reports_scheduled_unique
  ON line_reports (family_id, child_id, report_date)
  WHERE trigger_source = 'scheduled' AND status IN ('sent', 'preview_saved');
