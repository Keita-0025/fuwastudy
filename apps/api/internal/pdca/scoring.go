package pdca

import (
	"context"
	"time"
)

type evaluatedAttempt struct {
	valid            bool
	skillID          string
	subjectID        string
	expectedID       string
	difficultyTag    string
	discoveryType    string
	targetResponseMs int
	usedHint         bool
	isCorrect        bool
	ignoredRapid     bool
	answeredAt       time.Time
}

func (e *Engine) evaluateAttemptInput(ctx context.Context, childID string, in AttemptInput, now time.Time) (evaluatedAttempt, error) {
	mode := SessionMode(in.Mode)
	isTestMode := mode == ModeCrownTest || mode == ModeRevenge || mode == ModeSurpriseMastery
	ignoredRapid := (isTestMode && in.ResponseMs < MinValidTestResponseMs) ||
		(mode == ModePractice && in.ResponseMs < minPracticeResponseMs)

	answeredAt := in.AnsweredAt
	if answeredAt.IsZero() || answeredAt.After(now) {
		answeredAt = now
	}

	q, ok := e.repo.ResolveQuestion(in.QuestionID)
	if !ok {
		return evaluatedAttempt{valid: false, answeredAt: answeredAt}, nil
	}
	if (in.SkillID != "" && in.SkillID != q.SkillID) || (in.SubjectID != "" && in.SubjectID != q.SubjectID) {
		return evaluatedAttempt{valid: false, answeredAt: answeredAt}, nil
	}

	ev := evaluatedAttempt{
		valid:            true,
		skillID:          q.SkillID,
		subjectID:        q.SubjectID,
		expectedID:       q.AnswerID,
		difficultyTag:    in.DifficultyTag,
		targetResponseMs: q.EffectiveTargetResponseMs(),
		usedHint:         in.UsedHint,
		ignoredRapid:     ignoredRapid,
		answeredAt:       answeredAt,
	}
	if ev.difficultyTag == "" {
		ev.difficultyTag = q.DifficultyTag
	}
	if q.Discovery != nil {
		ev.discoveryType = q.Discovery.Type
	}
	if q.Format != "handwriting" {
		ev.isCorrect = in.SelectedID == q.AnswerID
		return ev, nil
	}

	passed, forcedHint, err := e.verifyHandwritingAttempt(ctx, childID, q.SkillID, in.HandwritingID, isTestMode)
	if err != nil {
		return evaluatedAttempt{}, err
	}
	ev.isCorrect = passed && in.SelectedID == q.AnswerID
	if forcedHint {
		ev.usedHint = true
	}
	return ev, nil
}

func (e *Engine) verifyHandwritingAttempt(ctx context.Context, childID, skillID, handwritingID string, rejectReuse bool) (bool, bool, error) {
	if handwritingID == "" {
		return false, false, nil
	}
	records, err := e.store.ListHandwritings(ctx, childID)
	if err != nil {
		return false, false, err
	}
	var matched *HandwritingRecord
	for i := range records {
		if records[i].ID == handwritingID {
			matched = &records[i]
			break
		}
	}
	if matched == nil || matched.ChildID != childID || matched.SkillID != skillID {
		return false, false, nil
	}
	forcedHint := matched.GuideMode == "trace"
	if !matched.Passed {
		return false, forcedHint, nil
	}
	if rejectReuse {
		attempts, err := e.store.ListAttempts(ctx, childID)
		if err != nil {
			return false, forcedHint, err
		}
		for _, a := range attempts {
			if a.HandwritingID == handwritingID && a.IsCorrect {
				return false, forcedHint, nil
			}
		}
	}
	return true, forcedHint, nil
}
