package curriculum

type SubjectPlugin struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Icon         string `json:"icon"`
	LayerDefault int    `json:"layer_default"`
	Wave         int    `json:"wave"`
	Enabled      bool   `json:"enabled"`
	Color        string `json:"color"`
}

type UnitBlock struct {
	ID        string   `json:"id"`
	SubjectID string   `json:"subject_id"`
	Title     string   `json:"title"`
	Order     int      `json:"order"`
	SkillIDs  []string `json:"skill_ids"`
}

type Skill struct {
	ID              string   `json:"id"`
	SubjectID       string   `json:"subject_id"`
	Layer           int      `json:"layer"`
	UnitID          string   `json:"unit_id"`
	Title           string   `json:"title"`
	Label           string   `json:"label"`
	TargetChar      string   `json:"target_char"`
	GradeWave       int      `json:"grade_wave"`
	PrerequisiteIDs []string `json:"prerequisite_ids"`
	ConfusionPeers  []string `json:"confusion_peers"`
}

type QuestionOption struct {
	ID        string `json:"id"`
	Label     string `json:"label"`
	Emoji     string `json:"emoji,omitempty"`
	SpeakText string `json:"speak_text,omitempty"`
}

type DiscoveryConfig struct {
	Type   string         `json:"type"`
	Prompt string         `json:"prompt"`
	Data   map[string]any `json:"data"`
}

type Question struct {
	ID               string           `json:"id"`
	SkillID          string           `json:"skill_id"`
	SubjectID        string           `json:"subject_id"`
	Layer            int              `json:"layer"`
	Format           string           `json:"format"`
	Prompt           string           `json:"prompt"`
	SpeakText        string           `json:"speak_text"`
	SpeakLang        string           `json:"speak_lang"`
	AudioURL         string           `json:"audio_url,omitempty"`
	AudioOff         bool             `json:"audio_off"`
	AllowAudioRead   bool             `json:"allow_audio_read"`
	TargetResponseMs int              `json:"target_response_ms"`
	VisualEmoji      string           `json:"visual_emoji,omitempty"`
	ClockHour        int              `json:"clock_hour,omitempty"`
	ClockMinute      int              `json:"clock_minute,omitempty"`
	HandwritingChar  string           `json:"handwriting_char,omitempty"`
	HandwritingGuide string           `json:"handwriting_guide,omitempty"`
	ExpectedStrokes  int              `json:"expected_strokes,omitempty"`
	Options          []QuestionOption `json:"options"`
	AnswerID         string           `json:"answer_id"`
	Role             string           `json:"role,omitempty"`
	DifficultyTag    string           `json:"difficulty_tag,omitempty"`
	ConfusionPairKey string           `json:"confusion_pair_key,omitempty"`
	Discovery        *DiscoveryConfig `json:"discovery,omitempty"`
}

const (
	DefaultLayer1ChoiceTargetMs  = 4000
	DefaultHandwritingTargetMs   = 12000
	DefaultLayer2ReadingTargetMs = 9000
	DefaultLayer3ThinkTargetMs   = 10000
)

func DefaultTargetResponseMs(q Question) int {
	switch {
	case q.Format == "handwriting":
		return DefaultHandwritingTargetMs
	case q.Layer == 2 || q.Format == "sentence_picture":
		return DefaultLayer2ReadingTargetMs
	case q.Layer == 3 || q.Format == "thinking_choice":
		return DefaultLayer3ThinkTargetMs
	default:
		return DefaultLayer1ChoiceTargetMs
	}
}

func (q Question) EffectiveTargetResponseMs() int {
	if q.TargetResponseMs > 0 {
		return q.TargetResponseMs
	}
	return DefaultTargetResponseMs(q)
}

func NormalizeQuestion(q Question) Question {
	if q.Format == "sentence_picture" {
		q.AudioOff = true
		q.AllowAudioRead = false
	} else {
		q.AllowAudioRead = !q.AudioOff
	}
	if q.TargetResponseMs <= 0 {
		q.TargetResponseMs = DefaultTargetResponseMs(q)
	}
	return q
}

type SecretLetter struct {
	ID            string   `json:"id"`
	SenderType    string   `json:"sender_type"`
	SenderName    string   `json:"sender_name"`
	RareEnvelope  bool     `json:"rare_envelope"`
	Title         string   `json:"title"`
	Body          string   `json:"body"`
	RequiredChars []string `json:"required_chars"`
}

type GachaItem struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Rarity      int    `json:"rarity"`
	Category    string `json:"category"`
	Slot        string `json:"slot,omitempty"`
	Emoji       string `json:"emoji"`
	Description string `json:"description"`
	ShardCost   int    `json:"shard_cost"`
}
