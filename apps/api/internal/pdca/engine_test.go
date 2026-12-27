package pdca_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
)

type fixedClock struct {
	current time.Time
}

func (c *fixedClock) Now() time.Time          { return c.current }
func (c *fixedClock) Advance(d time.Duration) { c.current = c.current.Add(d) }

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

func loadTestRepo(t *testing.T) *curriculum.Repository {
	t.Helper()
	repo, err := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	if err != nil {
		t.Fatalf("load repo: %v", err)
	}
	return repo
}

func TestPracticeSessionSameSubjectDelayedTestAndBlankHandwriting(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	engine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, &stubRandom{})

	sess, err := engine.StartSession(ctx, "c1", clk.Now(), "japanese", "", pdca.ModePractice)
	if err != nil {
		t.Fatalf("StartSession failed: %v", err)
	}
	if len(sess.Questions) != 10 {
		t.Fatalf("expected 10 questions in practice set, got %d", len(sess.Questions))
	}
	for i, q := range sess.Questions {
		if q.SubjectID != "japanese" {
			t.Errorf("question[%d] leaked subject %s", i, q.SubjectID)
		}
	}
	if sess.Questions[0].Role != "new_encounter" || sess.Questions[0].Format != "handwriting" {
		t.Errorf("q[0] unexpected: role=%s format=%s", sess.Questions[0].Role, sess.Questions[0].Format)
	}
	if sess.Questions[1].SkillID == sess.Questions[2].SkillID {
		t.Error("delayed spacers must be distinct skills")
	}
	if sess.Questions[3].Role != "delayed_recall" || sess.Questions[3].SkillID != sess.Questions[0].SkillID || sess.Questions[3].Format != "handwriting" {
		t.Errorf("q[3] must be delayed handwriting recall of %s, got %+v", sess.Questions[0].SkillID, sess.Questions[3])
	}

	crownSess, err := engine.StartSession(ctx, "c1", clk.Now(), "japanese", "jp-u1", pdca.ModeCrownTest)
	if err != nil {
		t.Fatalf("StartSession crown_test failed: %v", err)
	}
	hasBlankHW := false
	for _, q := range crownSess.Questions {
		if q.Format == "handwriting" && q.HandwritingGuide == "blank" {
			hasBlankHW = true
		}
	}
	if !hasBlankHW {
		t.Fatal("expected crown_test for japanese to include blank handwriting questions")
	}
}

func TestAntiGamingNoPrematureSurpriseMasteryAndDiscoveryRequired(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	engine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, &stubRandom{})

	_, _, _ = engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "p1", SessionID: "s1", QuestionID: "q_jp_hira_あ_listen",
		SkillID: "jp_hira_あ", SubjectID: "japanese", Mode: "practice",
		SelectedID: "opt_あ", IsCorrect: true, ResponseMs: 1200, AnsweredAt: clk.Now(),
	}})
	outJump, _, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "jump1", SessionID: "s2", QuestionID: "q_jp_hira_あ_listen",
		SkillID: "jp_hira_あ", SubjectID: "japanese", Mode: "surprise_mastery",
		SelectedID: "opt_あ", IsCorrect: true, ResponseMs: 1200, AnsweredAt: clk.Now(),
	}})
	if outJump[0].MasteryState == pdca.StateMastered {
		t.Fatal("practice-only skill must not jump directly to StateMastered")
	}

	outNoDisc, stonesNoDisc, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "rev_nodisc", SessionID: "s3", QuestionID: "q_jp_hira_ぬ_listen",
		SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "revenge",
		SelectedID: "opt_ぬ", IsCorrect: true, DiscoveryCompleted: false, ResponseMs: 1500, AnsweredAt: clk.Now(),
	}})
	if !outNoDisc[0].NeedsDiscovery || stonesNoDisc != 0 {
		t.Fatalf("revenge without discovery_completed must require discovery and award 0 stones: %+v stones=%d", outNoDisc, stonesNoDisc)
	}

	outSpoof, stonesSpoof, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "spoof1", SessionID: "s4", QuestionID: "q_jp_hira_ぬ_listen",
		SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "crown_test",
		SelectedID: "opt_d0_め", IsCorrect: true, ResponseMs: 1500, AnsweredAt: clk.Now(),
	}})
	if !outSpoof[0].NeedsDiscovery || stonesSpoof != 0 {
		t.Fatalf("spoofed is_correct must be rejected by server answer check: %+v stones=%d", outSpoof, stonesSpoof)
	}
}

func TestFullPDCALifecycleRetreatRevengeAndNextDayMastery(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	engine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, &stubRandom{})

	outRapid, stonesRapid, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "rapid1", SessionID: "s1", QuestionID: "q_jp_hira_ぬ_listen",
		SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "crown_test",
		SelectedID: "opt_ぬ", IsCorrect: true, ResponseMs: 499, AnsweredAt: clk.Now(),
	}})
	if !outRapid[0].IgnoredRapidTap || stonesRapid != 0 {
		t.Fatalf("499ms must be ignored: %+v", outRapid)
	}

	out1, _, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "miss1", SessionID: "s1", QuestionID: "q_jp_hira_ぬ_listen",
		SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "crown_test",
		SelectedID: "opt_d0_め", IsCorrect: false, ResponseMs: 2500, AnsweredAt: clk.Now(),
	}})
	out2, _, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "miss2", SessionID: "s1", QuestionID: "q_jp_hira_ぬ_listen",
		SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "crown_test",
		SelectedID: "opt_d0_め", IsCorrect: false, ResponseMs: 2400, AnsweredAt: clk.Now(),
	}})
	if !out1[0].NeedsDiscovery || out1[0].GracefulRetreat || !out2[0].GracefulRetreat {
		t.Fatalf("unexpected retreat behavior: out1=%+v out2=%+v", out1, out2)
	}

	outRev, stonesRev, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "rev1", SessionID: "s2", QuestionID: "q_jp_hira_ぬ_listen",
		SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "revenge",
		SelectedID: "opt_ぬ", IsCorrect: true, DiscoveryCompleted: true, ResponseMs: 1800, AnsweredAt: clk.Now(),
	}})
	if outRev[0].MasteryState != pdca.StateCrownReady || stonesRev != pdca.RewardRevengeStones {
		t.Fatalf("revenge pass failed: %+v stones=%d", outRev, stonesRev)
	}

	clk.Advance(23 * time.Hour)
	outEarly, _, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "surp_early", SessionID: "s3", QuestionID: "q_jp_hira_ぬ_listen",
		SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "surprise_mastery",
		SelectedID: "opt_ぬ", IsCorrect: true, ResponseMs: 1500, AnsweredAt: clk.Now(),
	}})
	if outEarly[0].MasteryState == pdca.StateMastered {
		t.Fatal("must not master before 24h")
	}

	clk.Advance(24 * time.Hour)
	outMaster, stonesMaster, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "surp_master", SessionID: "s4", QuestionID: "q_jp_hira_ぬ_listen",
		SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "surprise_mastery",
		SelectedID: "opt_ぬ", IsCorrect: true, ResponseMs: 4000, AnsweredAt: clk.Now(),
	}})
	if outMaster[0].MasteryState != pdca.StateMastered || stonesMaster != pdca.RewardSurpriseMasteryStones {
		t.Fatalf("expected mastery at 4000ms boundary: %+v stones=%d", outMaster, stonesMaster)
	}

	_, farmStones, _ := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{{
		ClientEventID: "surp_farm", SessionID: "s5", QuestionID: "q_jp_hira_ぬ_listen",
		SkillID: "jp_hira_ぬ", SubjectID: "japanese", Mode: "surprise_mastery",
		SelectedID: "opt_ぬ", IsCorrect: true, ResponseMs: 1200, AnsweredAt: clk.Now(),
	}})
	if farmStones == pdca.RewardSurpriseMasteryStones {
		t.Fatal("already mastered skill must not award +50 surprise mastery bonus again")
	}
}
