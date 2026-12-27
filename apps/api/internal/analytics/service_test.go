package analytics_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/analytics"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
)

type fixedClock struct {
	current time.Time
}

func (c *fixedClock) Now() time.Time { return c.current }

type stubRandom struct {
	seq int
}

func (r *stubRandom) Intn(n int) int {
	if n <= 1 {
		return 0
	}
	r.seq++
	return r.seq % n
}

func (r *stubRandom) NewID(prefix string) string {
	r.seq++
	return fmt.Sprintf("%s_%04d", prefix, r.seq)
}

func TestAnalyticsLatencyGapConfusionAndLayerSeparation(t *testing.T) {
	ctx := context.Background()
	repo, err := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	if err != nil {
		t.Fatalf("load repo: %v", err)
	}
	clk := &fixedClock{current: time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC)}
	engine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, &stubRandom{})
	svc := analytics.NewService(repo, engine)

	_, _, _ = engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{
		{ClientEventID: "a1", SessionID: "s1", QuestionID: "q_jp_hira_あ_listen", SkillID: "jp_hira_あ", SubjectID: "japanese", Mode: "practice", SelectedID: "opt_あ", IsCorrect: true, ResponseMs: 2000, AnsweredAt: clk.Now()},
		{ClientEventID: "a2", SessionID: "s1", QuestionID: "q_jp_hira_ぬ_listen", SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "crown_test", SelectedID: "opt_d0_め", IsCorrect: false, ResponseMs: 3200, AnsweredAt: clk.Now()},
		{ClientEventID: "a3", SessionID: "s1", QuestionID: "q_jp_hira_ぬ_listen", SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "crown_test", SelectedID: "opt_d0_め", IsCorrect: false, ResponseMs: 3100, AnsweredAt: clk.Now()},
		{ClientEventID: "a4_rapid", SessionID: "s1", QuestionID: "q_jp_hira_ぬ_listen", SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "crown_test", SelectedID: "opt_d0_め", IsCorrect: false, ResponseMs: 200, AnsweredAt: clk.Now()},
		{ClientEventID: "m1", SessionID: "s1", QuestionID: "q_math_add_1_2", SkillID: "math_add_1_2", SubjectID: "math", Mode: "crown_test", SelectedID: "opt_3", IsCorrect: true, ResponseMs: 1800, DifficultyTag: "sum_le_5", AnsweredAt: clk.Now()},
		{ClientEventID: "m2", SessionID: "s1", QuestionID: "q_math_add_7_5", SkillID: "math_add_7_5", SubjectID: "math", Mode: "crown_test", SelectedID: "opt_12", IsCorrect: true, ResponseMs: 8900, DifficultyTag: "sum_ge_6", AnsweredAt: clk.Now()},
	})

	report, err := svc.BuildDashboard(ctx, "c1")
	if err != nil {
		t.Fatalf("BuildDashboard failed: %v", err)
	}
	if len(report.LayerHeatmap) != 3 {
		t.Fatalf("expected 3 layers, got %d", len(report.LayerHeatmap))
	}
	if report.LayerHeatmap[0].PracticeCleared == 0 || report.LayerHeatmap[0].SelfMastered != 0 {
		t.Fatalf("layer 1 must distinguish practice_cleared=%d from self_mastered=%d",
			report.LayerHeatmap[0].PracticeCleared, report.LayerHeatmap[0].SelfMastered)
	}
	if len(report.LatencyGaps) != 1 || report.LatencyGaps[0].Ratio < 4.0 {
		t.Fatalf("expected math latency gap to be detected, got %+v", report.LatencyGaps)
	}
	if len(report.ConfusionPairs) == 0 || report.ConfusionPairs[0].Expected != "ぬ" || report.ConfusionPairs[0].ConfusedWith != "め" || report.ConfusionPairs[0].Count != 2 {
		t.Fatalf("expected ぬ<->め count=2 (excluding rapid tap), got %+v", report.ConfusionPairs)
	}

	emptyReport, err := svc.BuildDashboard(ctx, "c_empty")
	if err != nil {
		t.Fatalf("empty BuildDashboard failed: %v", err)
	}
	if emptyReport.LatencyGaps == nil || emptyReport.ConfusionPairs == nil || emptyReport.SkillStats == nil || emptyReport.PDCAHistory == nil || emptyReport.HandwritingGallery == nil {
		t.Fatal("empty analytics report must never return nil slices")
	}
}
