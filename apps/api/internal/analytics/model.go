package analytics

type LayerHeatmap struct {
	Layer           int     `json:"layer"`
	Name            string  `json:"name"`
	TotalSkills     int     `json:"total_skills"`
	PracticeCleared int     `json:"practice_cleared"`
	SelfMastered    int     `json:"self_mastered"`
	AccuracyPct     float64 `json:"accuracy_pct"`
	AvgResponseMs   int     `json:"avg_response_ms"`
}

type SkillStat struct {
	SkillID         string  `json:"skill_id"`
	SubjectID       string  `json:"subject_id"`
	Layer           int     `json:"layer"`
	Label           string  `json:"label"`
	Attempts        int     `json:"attempts"`
	AccuracyPct     float64 `json:"accuracy_pct"`
	AvgResponseMs   int     `json:"avg_response_ms"`
	Status          string  `json:"status"`
	PracticeCleared bool    `json:"practice_cleared"`
	SelfMastered    bool    `json:"self_mastered"`
}

type LatencyGap struct {
	SubjectID string  `json:"subject_id"`
	Title     string  `json:"title"`
	FastLabel string  `json:"fast_label"`
	FastMs    int     `json:"fast_ms"`
	SlowLabel string  `json:"slow_label"`
	SlowMs    int     `json:"slow_ms"`
	Ratio     float64 `json:"ratio"`
	Insight   string  `json:"insight"`
}

type ConfusionPair struct {
	SubjectID    string `json:"subject_id"`
	Expected     string `json:"expected"`
	ConfusedWith string `json:"confused_with"`
	Count        int    `json:"count"`
}

type PDCAHistoryItem struct {
	ID            string `json:"id"`
	SkillID       string `json:"skill_id"`
	SkillLabel    string `json:"skill_label"`
	StumbledAt    string `json:"stumbled_at"`
	DiscoveryType string `json:"discovery_type"`
	RevengePassed bool   `json:"revenge_passed"`
	MasteredAt    string `json:"mastered_at"`
}

type HandwritingItem struct {
	ID         string `json:"id"`
	SkillID    string `json:"skill_id"`
	TargetChar string `json:"target_char"`
	Score      int    `json:"score"`
	Passed     bool   `json:"passed"`
	ImageURL   string `json:"image_url"`
	CreatedAt  string `json:"created_at"`
}

type TwoMonthGoal struct {
	ID      string  `json:"id"`
	Label   string  `json:"label"`
	Current int     `json:"current"`
	Target  int     `json:"target"`
	Percent float64 `json:"percent"`
}

type DashboardReport struct {
	LayerHeatmap       []LayerHeatmap    `json:"layer_heatmap"`
	SkillStats         []SkillStat       `json:"skill_stats"`
	LatencyGaps        []LatencyGap      `json:"latency_gaps"`
	ConfusionPairs     []ConfusionPair   `json:"confusion_pairs"`
	PDCAHistory        []PDCAHistoryItem `json:"pdca_history"`
	HandwritingGallery []HandwritingItem `json:"handwriting_gallery"`
	TwoMonthGoals      []TwoMonthGoal    `json:"two_month_goals"`
}

type DailyPositiveSummary struct {
	TodayAttempts      int
	NewlyClearedLabels []string
	RevengeLabels      []string
	BestHandwritingURL string
	BestHandwritingChr string
	TryingSkillLabels  []string
	TopConfusionHint   string
}
