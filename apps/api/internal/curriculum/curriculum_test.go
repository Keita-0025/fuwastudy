package curriculum_test

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

func TestContentIntegrityPassesForRepositoryContent(t *testing.T) {
	contentDir := filepath.Join("..", "..", "..", "..", "content")
	repo, err := curriculum.LoadFromDir(contentDir)
	if err != nil {
		t.Fatalf("LoadFromDir failed: %v", err)
	}
	errs := curriculum.Validate(repo)
	if len(errs) > 0 {
		t.Fatalf("expected zero validation errors, got %d: %v", len(errs), errs)
	}
	if len(repo.Letters()) < 30 {
		t.Errorf("expected at least 30 secret letters, got %d", len(repo.Letters()))
	}
}

func TestEvaluateHandwritingBoundariesAndMidpointMirror(t *testing.T) {
	validShi := [][]curriculum.StrokePoint{
		{{X: 0.32, Y: 0.16}, {X: 0.34, Y: 0.68}, {X: 0.76, Y: 0.72}},
	}
	res := curriculum.EvaluateHandwriting("し", 1, validShi)
	if !res.Passed || res.MirrorDetected || !res.StrokeCountOK {
		t.Fatalf("expected valid し to pass, got %+v", res)
	}

	mirroredShi := [][]curriculum.StrokePoint{
		{{X: 0.68, Y: 0.16}, {X: 0.66, Y: 0.68}, {X: 0.24, Y: 0.72}},
	}
	mirRes := curriculum.EvaluateHandwriting("し", 1, mirroredShi)
	if mirRes.Passed || !mirRes.MirrorDetected {
		t.Fatalf("expected mirrored し to fail with mirror_detected=true, got %+v", mirRes)
	}

	validKu := [][]curriculum.StrokePoint{
		{{X: 0.66, Y: 0.16}, {X: 0.30, Y: 0.50}, {X: 0.68, Y: 0.86}},
	}
	kuRes := curriculum.EvaluateHandwriting("く", 1, validKu)
	if !kuRes.Passed || kuRes.MirrorDetected {
		t.Fatalf("expected valid く to pass, got %+v", kuRes)
	}
	mirroredKu := [][]curriculum.StrokePoint{
		{{X: 0.34, Y: 0.16}, {X: 0.70, Y: 0.50}, {X: 0.32, Y: 0.86}},
	}
	mirKuRes := curriculum.EvaluateHandwriting("く", 1, mirroredKu)
	if mirKuRes.Passed || !mirKuRes.MirrorDetected {
		t.Fatalf("expected mirrored く to fail with mirror_detected=true, got %+v", mirKuRes)
	}

	tapCheat := [][]curriculum.StrokePoint{
		{{X: 0.5, Y: 0.5}, {X: 0.51, Y: 0.51}},
	}
	tapRes := curriculum.EvaluateHandwriting("し", 1, tapCheat)
	if tapRes.Passed {
		t.Fatalf("expected tiny tap stroke to fail, got %+v", tapRes)
	}

	missingStroke := [][]curriculum.StrokePoint{
		{{X: 0.25, Y: 0.2}, {X: 0.35, Y: 0.78}},
	}
	missRes := curriculum.EvaluateHandwriting("い", 2, missingStroke)
	if missRes.Passed || missRes.StrokeCountOK {
		t.Fatalf("expected missing stroke to fail, got %+v", missRes)
	}

	for _, r := range []curriculum.HandwritingResult{res, mirRes, kuRes, mirKuRes, tapRes, missRes} {
		if strings.Contains(r.Feedback, "❌") || strings.Contains(r.Feedback, "バツ") {
			t.Errorf("feedback must not contain negative cross markers: %s", r.Feedback)
		}
	}
}

func TestHandwritingTextbookVariantsAndMirrorRejection(t *testing.T) {
	mirror := func(strokes [][]curriculum.StrokePoint) [][]curriculum.StrokePoint {
		out := make([][]curriculum.StrokePoint, len(strokes))
		for i, s := range strokes {
			m := make([]curriculum.StrokePoint, len(s))
			for j, p := range s {
				m[j] = curriculum.StrokePoint{X: 1.0 - p.X, Y: p.Y}
			}
			out[i] = m
		}
		return out
	}

	cases := []struct {
		name     string
		char     string
		expected int
		strokes  [][]curriculum.StrokePoint
	}{
		{
			name: "ki_4_strokes", char: "き", expected: 4,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.24, Y: 0.26}, {X: 0.50, Y: 0.24}, {X: 0.76, Y: 0.22}},
				{{X: 0.22, Y: 0.46}, {X: 0.50, Y: 0.44}, {X: 0.78, Y: 0.42}},
				{{X: 0.44, Y: 0.14}, {X: 0.52, Y: 0.38}, {X: 0.62, Y: 0.60}},
				{{X: 0.30, Y: 0.72}, {X: 0.48, Y: 0.82}, {X: 0.72, Y: 0.80}},
			},
		},
		{
			name: "ki_3_strokes_connected", char: "き", expected: 4,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.24, Y: 0.26}, {X: 0.50, Y: 0.24}, {X: 0.76, Y: 0.22}},
				{{X: 0.22, Y: 0.46}, {X: 0.50, Y: 0.44}, {X: 0.78, Y: 0.42}},
				{{X: 0.44, Y: 0.14}, {X: 0.58, Y: 0.62}, {X: 0.72, Y: 0.80}},
			},
		},
		{
			name: "sa_3_strokes", char: "さ", expected: 3,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.22, Y: 0.32}, {X: 0.50, Y: 0.28}, {X: 0.78, Y: 0.24}},
				{{X: 0.44, Y: 0.14}, {X: 0.54, Y: 0.38}, {X: 0.66, Y: 0.58}},
				{{X: 0.28, Y: 0.72}, {X: 0.48, Y: 0.82}, {X: 0.72, Y: 0.80}},
			},
		},
		{
			name: "sa_2_strokes_connected", char: "さ", expected: 3,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.22, Y: 0.32}, {X: 0.50, Y: 0.28}, {X: 0.78, Y: 0.24}},
				{{X: 0.44, Y: 0.14}, {X: 0.60, Y: 0.62}, {X: 0.72, Y: 0.80}},
			},
		},
		{
			name: "ri_2_strokes", char: "り", expected: 2,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.28, Y: 0.20}, {X: 0.28, Y: 0.50}, {X: 0.34, Y: 0.72}},
				{{X: 0.70, Y: 0.18}, {X: 0.72, Y: 0.54}, {X: 0.54, Y: 0.86}},
			},
		},
		{
			name: "ri_1_stroke_connected", char: "り", expected: 2,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.28, Y: 0.20}, {X: 0.68, Y: 0.42}, {X: 0.54, Y: 0.86}},
			},
		},
		{
			name: "so_1_stroke", char: "そ", expected: 1,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.30, Y: 0.22}, {X: 0.64, Y: 0.34}, {X: 0.66, Y: 0.82}},
			},
		},
		{
			name: "so_2_strokes_split", char: "そ", expected: 1,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.30, Y: 0.20}, {X: 0.64, Y: 0.24}, {X: 0.34, Y: 0.46}},
				{{X: 0.22, Y: 0.48}, {X: 0.68, Y: 0.52}, {X: 0.62, Y: 0.84}},
			},
		},
		{
			name: "fu_4_strokes", char: "ふ", expected: 4,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.44, Y: 0.16}, {X: 0.50, Y: 0.22}, {X: 0.56, Y: 0.26}},
				{{X: 0.46, Y: 0.40}, {X: 0.56, Y: 0.62}, {X: 0.48, Y: 0.80}},
				{{X: 0.22, Y: 0.62}, {X: 0.24, Y: 0.70}, {X: 0.28, Y: 0.78}},
				{{X: 0.76, Y: 0.58}, {X: 0.80, Y: 0.66}, {X: 0.84, Y: 0.74}},
			},
		},
		{
			name: "fu_3_strokes_connected", char: "ふ", expected: 4,
			strokes: [][]curriculum.StrokePoint{
				{{X: 0.44, Y: 0.16}, {X: 0.58, Y: 0.52}, {X: 0.46, Y: 0.80}},
				{{X: 0.22, Y: 0.62}, {X: 0.24, Y: 0.70}, {X: 0.28, Y: 0.78}},
				{{X: 0.76, Y: 0.58}, {X: 0.80, Y: 0.66}, {X: 0.84, Y: 0.74}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			okRes := curriculum.EvaluateHandwriting(tc.char, tc.expected, tc.strokes)
			if !okRes.Passed || okRes.MirrorDetected {
				t.Fatalf("expected %s (%s) to pass, got %+v", tc.char, tc.name, okRes)
			}
			mirRes := curriculum.EvaluateHandwriting(tc.char, tc.expected, mirror(tc.strokes))
			if mirRes.Passed {
				t.Fatalf("expected mirrored %s (%s) to fail, got %+v", tc.char, tc.name, mirRes)
			}
		})
	}

	wrongStrokeCountKi := [][]curriculum.StrokePoint{
		{{X: 0.24, Y: 0.26}, {X: 0.76, Y: 0.22}},
		{{X: 0.22, Y: 0.46}, {X: 0.78, Y: 0.42}},
	}
	if res := curriculum.EvaluateHandwriting("き", 4, wrongStrokeCountKi); res.Passed || res.StrokeCountOK {
		t.Fatalf("expected 2-stroke き to fail stroke count check, got %+v", res)
	}
}

func TestDynamicVariantsDecodeRoundTripAndTamperRejection(t *testing.T) {
	contentDir := filepath.Join("..", "..", "..", "..", "content")
	repo, err := curriculum.LoadFromDir(contentDir)
	if err != nil {
		t.Fatalf("LoadFromDir failed: %v", err)
	}

	for _, sk := range repo.Skills() {
		cands := repo.DynamicCandidates(sk.ID)
		if len(cands) < 3 {
			t.Fatalf("skill %s (%s) expected >= 3 candidates, got %d", sk.ID, sk.SubjectID, len(cands))
		}
		for _, cand := range cands {
			resolved, ok := repo.ResolveQuestion(cand.ID)
			if !ok {
				t.Fatalf("ResolveQuestion failed for generated candidate %s", cand.ID)
			}
			if resolved.AnswerID != cand.AnswerID || resolved.SkillID != sk.ID || resolved.TargetResponseMs <= 0 {
				t.Fatalf("resolved mismatch for %s: got %+v want answer=%s", cand.ID, resolved, cand.AnswerID)
			}
			if resolved.Format == "sentence_picture" && (resolved.AllowAudioRead || !resolved.AudioOff) {
				t.Fatalf("sentence_picture %s must disable audio", cand.ID)
			}
		}
	}

	tamperedIDs := []string{
		"",
		"dyn:",
		"dyn:math:math_add_1_2:99:99:0",
		"dyn:math:math_add_1_2:abc:1:0",
		"dyn:math:math_add_1_2:1:2:99",
		"dyn:math:unknown_skill:1:2:0",
		"dyn:clock:clock_short_3:13:0:0",
		"dyn:clock:clock_short_3:3:30:0",
		"dyn:clock:clock_half_3:3:0:0",
		"dyn:japanese:jp_hira_あ:hack:0",
		"dyn:japanese:jp_hira_あ:write:1",
		"dyn:english:en_alpha_A:picture:99",
		"dyn:reading:read_dog_meat:0",
		"dyn:math:math_add_1_2:01:02:00",
		"dyn:math:math_add_1_2:+1:+2:+0",
	}
	for _, badID := range tamperedIDs {
		if q, ok := repo.ResolveQuestion(badID); ok {
			t.Fatalf("expected tampered id %q to be rejected, got %+v", badID, q)
		}
	}
}

func TestLayer2Seion46ValidationRejectsNonSeionCharacters(t *testing.T) {
	validPrompts := []string{
		"いぬ は ほね を もつ",
		"ねこ は みるく を のむ",
		"とり は そら に いる",
		"「くま は もも を もつ。」",
	}
	for _, p := range validPrompts {
		if ok, bad := curriculum.ValidateLayer2SeionPrompt(p); !ok {
			t.Fatalf("expected seion46 prompt %q to pass, rejected rune %q", p, bad)
		}
	}

	invalidPrompts := []string{
		"",
		"いぬ が にく を たべる",
		"とり が そら を とぶ",
		"くま が りんご を もつ",
		"ぱんだ が いる",
		"きゃべつ を たべる",
	}
	for _, p := range invalidPrompts {
		if ok, _ := curriculum.ValidateLayer2SeionPrompt(p); ok {
			t.Fatalf("expected non-seion prompt %q to be rejected", p)
		}
	}
}
