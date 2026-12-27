package pdca

import (
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

type MasteryState string

const (
	StateNew           MasteryState = "new"
	StatePracticing    MasteryState = "practicing"
	StateProvisional   MasteryState = "provisional"
	StateRevengeNeeded MasteryState = "revenge_needed"
	StateCrownReady    MasteryState = "crown_ready"
	StateMastered      MasteryState = "mastered"
)

type SessionMode string

const (
	ModePractice        SessionMode = "practice"
	ModeCrownTest       SessionMode = "crown_test"
	ModeRevenge         SessionMode = "revenge"
	ModeSurpriseMastery SessionMode = "surprise_mastery"
)

const (
	MinValidTestResponseMs    = 500
	SurpriseMasteryFastMs     = 4000
	RetreatMissThreshold      = 2
	DelayedReviewWaitDuration = 24 * time.Hour
	IntroGearDuration         = 7 * 24 * time.Hour

	RewardPracticeStones        = 5
	RewardCrownTestStones       = 50
	RewardRevengeStones         = 30
	RewardSurpriseMasteryStones = 50
)

type SkillProgress struct {
	ChildID           string       `json:"child_id"`
	SkillID           string       `json:"skill_id"`
	SubjectID         string       `json:"subject_id"`
	MasteryState      MasteryState `json:"mastery_state"`
	PracticeCleared   bool         `json:"practice_cleared"`
	SelfMastered      bool         `json:"self_mastered"`
	ConsecutiveMisses int          `json:"consecutive_misses"`
	NextReviewAt      *time.Time   `json:"next_review_at,omitempty"`
	LastPracticedAt   *time.Time   `json:"last_practiced_at,omitempty"`
}

type AttemptInput struct {
	ClientEventID      string    `json:"client_event_id"`
	SessionID          string    `json:"session_id"`
	QuestionID         string    `json:"question_id"`
	SkillID            string    `json:"skill_id"`
	SubjectID          string    `json:"subject_id"`
	Mode               string    `json:"mode"`
	SelectedID         string    `json:"selected_id"`
	ExpectedID         string    `json:"expected_id"`
	IsCorrect          bool      `json:"is_correct"`
	ResponseMs         int       `json:"response_ms"`
	UsedHint           bool      `json:"used_hint"`
	DiscoveryCompleted bool      `json:"discovery_completed"`
	HandwritingID      string    `json:"handwriting_id"`
	DifficultyTag      string    `json:"difficulty_tag"`
	AnsweredAt         time.Time `json:"answered_at"`
}

type AttemptRecord struct {
	ID                 string    `json:"id"`
	ClientEventID      string    `json:"client_event_id"`
	ChildID            string    `json:"child_id"`
	SessionID          string    `json:"session_id"`
	QuestionID         string    `json:"question_id"`
	SkillID            string    `json:"skill_id"`
	SubjectID          string    `json:"subject_id"`
	Mode               string    `json:"mode"`
	SelectedID         string    `json:"selected_id"`
	ExpectedID         string    `json:"expected_id"`
	IsCorrect          bool      `json:"is_correct"`
	ResponseMs         int       `json:"response_ms"`
	UsedHint           bool      `json:"used_hint"`
	IgnoredRapidTap    bool      `json:"ignored_rapid_tap"`
	DiscoveryCompleted bool      `json:"discovery_completed"`
	DifficultyTag      string    `json:"difficulty_tag"`
	HandwritingID      string    `json:"handwriting_id"`
	AnsweredAt         time.Time `json:"answered_at"`
}

type AttemptOutcome struct {
	ClientEventID       string       `json:"client_event_id"`
	SkillID             string       `json:"skill_id"`
	Accepted            bool         `json:"accepted"`
	IgnoredRapidTap     bool         `json:"ignored_rapid_tap"`
	NeedsDiscovery      bool         `json:"needs_discovery"`
	GracefulRetreat     bool         `json:"graceful_retreat"`
	MasteryState        MasteryState `json:"mastery_state"`
	StonesAwarded       int          `json:"stones_awarded"`
	PracticeStoneCapped bool         `json:"-"`
	Message             string       `json:"message"`
}

type PDCACycle struct {
	ID                   string     `json:"id"`
	ChildID              string     `json:"child_id"`
	SkillID              string     `json:"skill_id"`
	DiscoveryType        string     `json:"discovery_type"`
	StumbledAt           time.Time  `json:"stumbled_at"`
	DiscoveryCompletedAt *time.Time `json:"discovery_completed_at,omitempty"`
	RevengePassed        bool       `json:"revenge_passed"`
	RevengePassedAt      *time.Time `json:"revenge_passed_at,omitempty"`
	MasteredAt           *time.Time `json:"mastered_at,omitempty"`
}

type HandwritingRecord struct {
	ID             string                     `json:"id"`
	ChildID        string                     `json:"child_id"`
	SkillID        string                     `json:"skill_id"`
	TargetChar     string                     `json:"target_char"`
	GuideMode      string                     `json:"guide_mode"`
	Score          int                        `json:"score"`
	Passed         bool                       `json:"passed"`
	MirrorDetected bool                       `json:"mirror_detected"`
	Strokes        [][]curriculum.StrokePoint `json:"strokes"`
	ImageURL       string                     `json:"image_url"`
	CreatedAt      time.Time                  `json:"created_at"`
}

type PlaySession struct {
	SessionID       string                `json:"session_id"`
	SubjectID       string                `json:"subject_id"`
	UnitID          string                `json:"unit_id,omitempty"`
	Mode            SessionMode           `json:"mode"`
	IntroGearActive bool                  `json:"intro_gear_active"`
	NoHint          bool                  `json:"no_hint"`
	Questions       []curriculum.Question `json:"questions"`
}
