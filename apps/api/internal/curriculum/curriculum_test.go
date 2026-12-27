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
	// Valid "し"
	validShi := [][]curriculum.StrokePoint{
		{{X: 0.32, Y: 0.16}, {X: 0.34, Y: 0.68}, {X: 0.76, Y: 0.72}},
	}
	res := curriculum.EvaluateHandwriting("し", 1, validShi)
	if !res.Passed || res.MirrorDetected || !res.StrokeCountOK {
		t.Fatalf("expected valid し to pass, got %+v", res)
	}

	// Mirrored "し"
	mirroredShi := [][]curriculum.StrokePoint{
		{{X: 0.68, Y: 0.16}, {X: 0.66, Y: 0.68}, {X: 0.24, Y: 0.72}},
	}
	mirRes := curriculum.EvaluateHandwriting("し", 1, mirroredShi)
	if mirRes.Passed || !mirRes.MirrorDetected {
		t.Fatalf("expected mirrored し to fail with mirror_detected=true, got %+v", mirRes)
	}

	// Valid "く" vs Mirrored "く" (midpoint check catches horizontal flip!)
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

	// Tiny tap-cheat stroke must not pass
	tapCheat := [][]curriculum.StrokePoint{
		{{X: 0.5, Y: 0.5}, {X: 0.51, Y: 0.51}},
	}
	tapRes := curriculum.EvaluateHandwriting("し", 1, tapCheat)
	if tapRes.Passed {
		t.Fatalf("expected tiny tap stroke to fail, got %+v", tapRes)
	}

	// Wrong stroke count for "い"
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
