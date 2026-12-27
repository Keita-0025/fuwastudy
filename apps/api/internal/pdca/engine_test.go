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

	day1Sess, err := engine.StartSession(ctx, "c1", clk.Now(), "japanese", "", pdca.ModePractice)
	if err != nil {
		t.Fatalf("StartSession Day-1 failed: %v", err)
	}
	if len(day1Sess.Questions) < 5 || len(day1Sess.Questions) > 6 {
		t.Fatalf("expected 5-6 questions on Day-1 bootstrap, got %d", len(day1Sess.Questions))
	}
	day1Skills := map[string]bool{}
	for i, q := range day1Sess.Questions {
		if q.SubjectID != "japanese" {
			t.Errorf("question[%d] leaked subject %s", i, q.SubjectID)
		}
		day1Skills[q.SkillID] = true
	}
	if len(day1Skills) > 2 {
		t.Fatalf("Day-1 bootstrap must introduce at most 2 skills, got %d (%v)", len(day1Skills), day1Skills)
	}
	if day1Sess.Questions[0].Role != "new_encounter" || day1Sess.Questions[0].Format != "handwriting" {
		t.Errorf("q[0] unexpected: role=%s format=%s", day1Sess.Questions[0].Role, day1Sess.Questions[0].Format)
	}
	if day1Sess.Questions[1].SkillID == day1Sess.Questions[2].SkillID {
		t.Error("delayed spacers must be distinct skills")
	}
	if day1Sess.Questions[3].Role != "delayed_recall" || day1Sess.Questions[3].SkillID != day1Sess.Questions[0].SkillID || day1Sess.Questions[3].Format != "handwriting" {
		t.Errorf("q[3] must be delayed handwriting recall of %s, got %+v", day1Sess.Questions[0].SkillID, day1Sess.Questions[3])
	}

	_, _, err = engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{
		{
			ClientEventID: "k1", SessionID: "s1", QuestionID: "q_jp_hira_あ_listen",
			SkillID: "jp_hira_あ", SubjectID: "japanese", Mode: "practice",
			SelectedID: "opt_あ", IsCorrect: true, ResponseMs: 1200, AnsweredAt: clk.Now(),
		},
		{
			ClientEventID: "k2", SessionID: "s1", QuestionID: "q_jp_hira_い_listen",
			SkillID: "jp_hira_い", SubjectID: "japanese", Mode: "practice",
			SelectedID: "opt_い", IsCorrect: true, ResponseMs: 1200, AnsweredAt: clk.Now(),
		},
	})
	if err != nil {
		t.Fatalf("RecordBatch known skills failed: %v", err)
	}

	sess, err := engine.StartSession(ctx, "c1", clk.Now(), "japanese", "", pdca.ModePractice)
	if err != nil {
		t.Fatalf("StartSession after known skills failed: %v", err)
	}
	if len(sess.Questions) != 10 {
		t.Fatalf("expected 10 questions in practice set after known skills exist, got %d", len(sess.Questions))
	}
	if sess.Questions[0].SkillID != "jp_hira_う" || sess.Questions[3].Role != "delayed_recall" || sess.Questions[3].SkillID != "jp_hira_う" {
		t.Errorf("expected next unlearned skill jp_hira_う with delayed recall, got q0=%s q3=%s(%s)", sess.Questions[0].SkillID, sess.Questions[3].SkillID, sess.Questions[3].Role)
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

func TestDynamicBossRevengeAvoidsRecentRepeatsAndEnforcesServerScoring(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	engine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, &stubRandom{})

	for _, subject := range []string{"math", "clock", "reading", "thinking", "english"} {
		sess1, err := engine.StartSession(ctx, "c1", clk.Now(), subject, "", pdca.ModeCrownTest)
		if err != nil {
			t.Fatalf("crown_test 1 for %s failed: %v", subject, err)
		}
		if len(sess1.Questions) == 0 {
			t.Fatalf("crown_test 1 for %s returned 0 questions", subject)
		}

		firstBySkill := map[string]curriculum.Question{}
		inputs := make([]pdca.AttemptInput, 0, len(sess1.Questions))
		for i, q := range sess1.Questions {
			firstBySkill[q.SkillID] = q
			inputs = append(inputs, pdca.AttemptInput{
				ClientEventID: fmt.Sprintf("ev_%s_1_%d", subject, i),
				SessionID:     sess1.SessionID,
				QuestionID:    q.ID,
				SkillID:       q.SkillID,
				SubjectID:     q.SubjectID,
				Mode:          string(pdca.ModeCrownTest),
				SelectedID:    q.AnswerID,
				IsCorrect:     false,
				ResponseMs:    1800,
				AnsweredAt:    clk.Now(),
			})
		}
		outcomes, stones, err := engine.RecordBatch(ctx, "c1", inputs)
		if err != nil {
			t.Fatalf("RecordBatch for %s failed: %v", subject, err)
		}
		if stones != len(sess1.Questions)*pdca.RewardCrownTestStones {
			t.Fatalf("%s dynamic authoritative scoring failed: stones=%d want=%d outcomes=%+v", subject, stones, len(sess1.Questions)*pdca.RewardCrownTestStones, outcomes)
		}

		sess2, err := engine.StartSession(ctx, "c1", clk.Now(), subject, "", pdca.ModeCrownTest)
		if err != nil {
			t.Fatalf("crown_test 2 for %s failed: %v", subject, err)
		}
		for _, q2 := range sess2.Questions {
			if q1, ok := firstBySkill[q2.SkillID]; ok {
				if q2.ID == q1.ID {
					t.Errorf("%s skill %s repeated question ID %s on consecutive crown_test", subject, q2.SkillID, q2.ID)
				}
			}
		}
	}

	outTamper, stonesTamper, err := engine.RecordBatch(ctx, "c1", []pdca.AttemptInput{
		{
			ClientEventID: "tamper_bad_id", SessionID: "s_tamper", QuestionID: "dyn:math:math_add_1_2:99:99:0",
			SkillID: "math_add_1_2", SubjectID: "math", Mode: "crown_test",
			SelectedID: "opt_198", IsCorrect: true, ResponseMs: 1500, AnsweredAt: clk.Now(),
		},
		{
			ClientEventID: "tamper_wrong_opt", SessionID: "s_tamper", QuestionID: "dyn:math:math_add_1_2:1:2:0",
			SkillID: "math_add_1_2", SubjectID: "math", Mode: "crown_test",
			SelectedID: "opt_d0_4", IsCorrect: true, ResponseMs: 1500, AnsweredAt: clk.Now(),
		},
		{
			ClientEventID: "tamper_skill_mismatch", SessionID: "s_tamper", QuestionID: "dyn:math:math_add_1_2:1:2:0",
			SkillID: "math_num_zero", SubjectID: "math", Mode: "crown_test",
			SelectedID: "opt_3", IsCorrect: true, ResponseMs: 1500, AnsweredAt: clk.Now(),
		},
	})
	if err != nil {
		t.Fatalf("tamper batch error: %v", err)
	}
	if stonesTamper != 0 || outTamper[0].Accepted || !outTamper[1].NeedsDiscovery || outTamper[2].Accepted {
		t.Fatalf("tampered dynamic attempts must be rejected safely: stones=%d outcomes=%+v", stonesTamper, outTamper)
	}

	var prevReadingID string
	for round := 1; round <= 5; round++ {
		rSess, rErr := engine.StartSession(ctx, "c_read_cycle", clk.Now(), "reading", "read-u1", pdca.ModeCrownTest)
		if rErr != nil {
			t.Fatalf("reading round %d failed: %v", round, rErr)
		}
		var targetQ curriculum.Question
		for _, q := range rSess.Questions {
			if q.SkillID == "read_dog_meat" {
				targetQ = q
				break
			}
		}
		if prevReadingID != "" && targetQ.ID == prevReadingID {
			t.Fatalf("reading round %d repeated immediate previous question %s", round, targetQ.ID)
		}
		prevReadingID = targetQ.ID
		_, _, _ = engine.RecordBatch(ctx, "c_read_cycle", []pdca.AttemptInput{{
			ClientEventID: fmt.Sprintf("read_r%d", round), SessionID: rSess.SessionID,
			QuestionID: targetQ.ID, SkillID: targetQ.SkillID, SubjectID: "reading",
			Mode: "crown_test", SelectedID: targetQ.AnswerID, IsCorrect: true, ResponseMs: 2500, AnsweredAt: clk.Now(),
		}})
	}
}

func TestAdventureMapStageUnlockAndLockedStageRejection(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	engine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, &stubRandom{})

	if _, err := engine.StartSession(ctx, "c1", clk.Now(), "math", "math-u2", pdca.ModePractice); err == nil {
		t.Fatal("expected locked stage math-u2 practice to return error")
	}
	if _, err := engine.StartSession(ctx, "c1", clk.Now(), "math", "math-u2", pdca.ModeCrownTest); err == nil {
		t.Fatal("expected locked stage math-u2 crown_test to return error")
	}

	u1Practice, err := engine.StartSession(ctx, "c1", clk.Now(), "math", "math-u1", pdca.ModePractice)
	if err != nil {
		t.Fatalf("unlocked math-u1 practice failed: %v", err)
	}
	if len(u1Practice.Questions) >= 4 && u1Practice.Questions[2].ID == u1Practice.Questions[3].ID {
		t.Fatalf("Day-1 non-handwriting practice must not repeat identical question back-to-back at q[2]/q[3]: %s", u1Practice.Questions[2].ID)
	}
	u1, _ := repo.Unit("math-u1")
	u1SkillSet := map[string]bool{}
	for _, sid := range u1.SkillIDs {
		u1SkillSet[sid] = true
	}
	for _, q := range u1Practice.Questions {
		if !u1SkillSet[q.SkillID] {
			t.Fatalf("math-u1 practice included non-unit skill %s", q.SkillID)
		}
	}

	autoPractice, err := engine.StartSession(ctx, "c1", clk.Now(), "math", "", pdca.ModePractice)
	if err != nil {
		t.Fatalf("unit-less math practice failed: %v", err)
	}
	for _, q := range autoPractice.Questions {
		if !u1SkillSet[q.SkillID] {
			t.Fatalf("unit-less practice leaked locked unit skill %s", q.SkillID)
		}
	}

	bossSess, err := engine.StartSession(ctx, "c1", clk.Now(), "math", "math-u1", pdca.ModeCrownTest)
	if err != nil {
		t.Fatalf("math-u1 crown_test failed: %v", err)
	}
	var inputs []pdca.AttemptInput
	for i, q := range bossSess.Questions {
		inputs = append(inputs, pdca.AttemptInput{
			ClientEventID: fmt.Sprintf("boss_u1_%d", i),
			SessionID:     bossSess.SessionID,
			QuestionID:    q.ID,
			SkillID:       q.SkillID,
			SubjectID:     "math",
			Mode:          string(pdca.ModeCrownTest),
			SelectedID:    q.AnswerID,
			IsCorrect:     true,
			ResponseMs:    2000,
			AnsweredAt:    clk.Now(),
		})
	}
	if _, _, err := engine.RecordBatch(ctx, "c1", inputs); err != nil {
		t.Fatalf("RecordBatch math-u1 boss failed: %v", err)
	}

	progMap, _ := engine.ProgressMap(ctx, "c1")
	st1, _ := pdca.FindUnitStage(repo.Units(), progMap, "math-u1")
	st2, _ := pdca.FindUnitStage(repo.Units(), progMap, "math-u2")
	st3, _ := pdca.FindUnitStage(repo.Units(), progMap, "math-u3")
	if !st1.BossCleared || st1.StageStatus != pdca.StageCleared {
		t.Fatalf("expected math-u1 cleared, got %+v", st1)
	}
	if !st2.Unlocked || st2.StageStatus != pdca.StageActive {
		t.Fatalf("expected math-u2 unlocked and active, got %+v", st2)
	}
	if st3.Unlocked || st3.StageStatus != pdca.StageLocked {
		t.Fatalf("expected math-u3 still locked, got %+v", st3)
	}

	if _, err := engine.StartSession(ctx, "c1", clk.Now(), "math", "math-u2", pdca.ModePractice); err != nil {
		t.Fatalf("expected unlocked math-u2 practice to succeed, got %v", err)
	}
}

func TestPerQuestionTargetResponseMsAndAuthoritativeHandwritingScoring(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	engine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, &stubRandom{})

	saveHW := func(childID, hwID, skillID, guide string, passed bool) {
		_ = engine.SaveHandwriting(ctx, pdca.HandwritingRecord{
			ID: hwID, ChildID: childID, SkillID: skillID, TargetChar: "あ",
			GuideMode: guide, Score: 90, Passed: passed, CreatedAt: clk.Now(),
		})
	}

	outNoHW, stonesNoHW, _ := engine.RecordBatch(ctx, "hw_bypass", []pdca.AttemptInput{{
		ClientEventID: "hw_bypass_1", SessionID: "s_hw", QuestionID: "q_jp_hira_あ_write",
		SkillID: "jp_hira_あ", SubjectID: "japanese", Mode: "crown_test",
		SelectedID: "handwriting_pass", IsCorrect: true, ResponseMs: 2000, AnsweredAt: clk.Now(),
	}})
	if stonesNoHW != 0 || !outNoHW[0].NeedsDiscovery {
		t.Fatalf("handwriting attempt without saved HandwritingRecord must fail: stones=%d out=%+v", stonesNoHW, outNoHW)
	}

	saveHW("hw_bypass", "hw_trace_only", "jp_hira_あ", "trace", true)
	outTrace, stonesTrace, _ := engine.RecordBatch(ctx, "hw_bypass", []pdca.AttemptInput{{
		ClientEventID: "hw_trace_1", SessionID: "s_hw", QuestionID: "q_jp_hira_あ_write",
		SkillID: "jp_hira_あ", SubjectID: "japanese", Mode: "crown_test",
		SelectedID: "handwriting_pass", IsCorrect: true, UsedHint: false, HandwritingID: "hw_trace_only",
		ResponseMs: 2000, AnsweredAt: clk.Now(),
	}})
	if outTrace[0].MasteryState == pdca.StateCrownReady || stonesTrace == pdca.RewardCrownTestStones {
		t.Fatalf("trace handwriting must force usedHint=true and not pass crown_test: stones=%d out=%+v", stonesTrace, outTrace)
	}

	cases := []struct {
		name       string
		questionID string
		skillID    string
		subjectID  string
		selectedID string
		isHW       bool
		slowMs     int
		passMs     int
	}{
		{"reading_9000ms", "q_read_dog_meat", "read_dog_meat", "reading", "opt_いぬが ほねを もっている", false, 9001, 9000},
		{"thinking_10000ms", "q_think_zero_add", "think_zero_add", "thinking", "opt_0は なにも ふえないから", false, 10001, 10000},
		{"handwriting_12000ms", "q_jp_hira_あ_write", "jp_hira_あ", "japanese", "handwriting_pass", true, 12001, 12000},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			hwCrown, hwSlow, hwPass := "", "", ""
			if tc.isHW {
				hwCrown, hwSlow, hwPass = "hw_c_"+tc.name, "hw_s_"+tc.name, "hw_p_"+tc.name
				saveHW(tc.name, hwCrown, tc.skillID, "blank", true)
				saveHW(tc.name, hwSlow, tc.skillID, "blank", true)
				saveHW(tc.name, hwPass, tc.skillID, "blank", true)
			}
			_, _, _ = engine.RecordBatch(ctx, tc.name, []pdca.AttemptInput{{
				ClientEventID: "crown_" + tc.name, SessionID: "s1", QuestionID: tc.questionID,
				SkillID: tc.skillID, SubjectID: tc.subjectID, Mode: "crown_test",
				SelectedID: tc.selectedID, HandwritingID: hwCrown, IsCorrect: true, ResponseMs: 3000, AnsweredAt: clk.Now(),
			}})
			clk.Advance(25 * time.Hour)
			outSlow, _, _ := engine.RecordBatch(ctx, tc.name, []pdca.AttemptInput{{
				ClientEventID: "slow_" + tc.name, SessionID: "s2", QuestionID: tc.questionID,
				SkillID: tc.skillID, SubjectID: tc.subjectID, Mode: "surprise_mastery",
				SelectedID: tc.selectedID, HandwritingID: hwSlow, IsCorrect: true, ResponseMs: tc.slowMs, AnsweredAt: clk.Now(),
			}})
			if outSlow[0].MasteryState == pdca.StateMastered {
				t.Fatalf("%s must not master at %dms", tc.name, tc.slowMs)
			}
			clk.Advance(25 * time.Hour)
			outPass, stones, _ := engine.RecordBatch(ctx, tc.name, []pdca.AttemptInput{{
				ClientEventID: "pass_" + tc.name, SessionID: "s3", QuestionID: tc.questionID,
				SkillID: tc.skillID, SubjectID: tc.subjectID, Mode: "surprise_mastery",
				SelectedID: tc.selectedID, HandwritingID: hwPass, IsCorrect: true, ResponseMs: tc.passMs, AnsweredAt: clk.Now(),
			}})
			if outPass[0].MasteryState != pdca.StateMastered || stones != pdca.RewardSurpriseMasteryStones {
				t.Fatalf("%s expected mastery at %dms boundary, got %+v stones=%d", tc.name, tc.passMs, outPass, stones)
			}

			outInvalid, _, _ := engine.RecordBatch(ctx, tc.name, []pdca.AttemptInput{{
				ClientEventID: "invalid_after_master_" + tc.name, SessionID: "s4", QuestionID: "dyn:math:nonexistent:1:2:0",
				SkillID: tc.skillID, SubjectID: tc.subjectID, Mode: "crown_test",
				SelectedID: "opt_3", IsCorrect: true, ResponseMs: 1200, AnsweredAt: clk.Now(),
			}})
			progMap, _ := engine.ProgressMap(ctx, tc.name)
			if outInvalid[0].Accepted || progMap[tc.skillID].MasteryState != pdca.StateMastered {
				t.Fatalf("invalid question_id must not downgrade mastered skill: out=%+v prog=%+v", outInvalid, progMap[tc.skillID])
			}
		})
	}
}
