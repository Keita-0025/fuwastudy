package pdca

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"math/big"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
)

const minPracticeResponseMs = 300

type Engine struct {
	repo  *curriculum.Repository
	store Store
	clock platform.Clock
}

func NewEngine(repo *curriculum.Repository, store Store, clock platform.Clock) *Engine {
	return &Engine{repo: repo, store: store, clock: clock}
}

// Public read methods for other modules (e.g. analytics) to preserve modular monolith boundaries.
func (e *Engine) ListProgress(ctx context.Context, childID string) ([]SkillProgress, error) {
	return e.store.ListProgress(ctx, childID)
}

func (e *Engine) ListAttempts(ctx context.Context, childID string) ([]AttemptRecord, error) {
	return e.store.ListAttempts(ctx, childID)
}

func (e *Engine) ListCycles(ctx context.Context, childID string) ([]PDCACycle, error) {
	return e.store.ListCycles(ctx, childID)
}

func (e *Engine) ListHandwritings(ctx context.Context, childID string) ([]HandwritingRecord, error) {
	return e.store.ListHandwritings(ctx, childID)
}

func (e *Engine) IsIntroGearActive(ctx context.Context, childID string, startedAt time.Time) (bool, error) {
	if e.clock.Now().Sub(startedAt) < IntroGearDuration {
		return true, nil
	}
	list, err := e.store.ListProgress(ctx, childID)
	if err != nil {
		return false, err
	}
	for _, p := range list {
		if p.SelfMastered {
			return false, nil
		}
	}
	return true, nil
}

func (e *Engine) ProgressMap(ctx context.Context, childID string) (map[string]SkillProgress, error) {
	list, err := e.store.ListProgress(ctx, childID)
	if err != nil {
		return nil, err
	}
	out := make(map[string]SkillProgress, len(list))
	for _, p := range list {
		out[p.SkillID] = p
	}
	return out, nil
}

func (e *Engine) MasteredHiraganaChars(ctx context.Context, childID string) (map[string]bool, error) {
	list, err := e.store.ListProgress(ctx, childID)
	if err != nil {
		return nil, err
	}
	chars := make(map[string]bool)
	for _, p := range list {
		if p.SubjectID != "japanese" {
			continue
		}
		if p.PracticeCleared || p.SelfMastered {
			if sk, ok := e.repo.Skill(p.SkillID); ok && sk.TargetChar != "" {
				chars[sk.TargetChar] = true
			}
		}
	}
	return chars, nil
}

func (e *Engine) CrownCount(ctx context.Context, childID string) (int, error) {
	list, err := e.store.ListProgress(ctx, childID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, p := range list {
		if p.SelfMastered || p.MasteryState == StateCrownReady {
			count++
		}
	}
	return count, nil
}

func (e *Engine) StartSession(ctx context.Context, childID string, startedAt time.Time, subjectID, unitID string, mode SessionMode) (PlaySession, error) {
	if _, ok := e.repo.Subject(subjectID); !ok {
		return PlaySession{}, fmt.Errorf("unknown subject: %s", subjectID)
	}
	introGear, err := e.IsIntroGearActive(ctx, childID, startedAt)
	if err != nil {
		return PlaySession{}, err
	}
	progMap, err := e.ProgressMap(ctx, childID)
	if err != nil {
		return PlaySession{}, err
	}
	subjectSkills := e.repo.SkillsBySubject(subjectID)
	if len(subjectSkills) == 0 {
		return PlaySession{}, fmt.Errorf("no skills in subject %s", subjectID)
	}

	var questions []curriculum.Question
	switch mode {
	case ModePractice:
		questions = e.buildPracticeSet(subjectSkills, progMap, introGear)
	case ModeCrownTest:
		questions = e.buildCrownTestSet(subjectSkills, unitID)
	case ModeRevenge:
		questions = e.buildRevengeSet(subjectSkills, progMap)
	case ModeSurpriseMastery:
		questions = e.buildSurpriseMasterySet(subjectSkills, progMap)
	default:
		return PlaySession{}, fmt.Errorf("unsupported mode: %s", mode)
	}
	if questions == nil {
		questions = []curriculum.Question{}
	}

	return PlaySession{
		SessionID:       newID("sess"),
		SubjectID:       subjectID,
		UnitID:          unitID,
		Mode:            mode,
		IntroGearActive: introGear,
		NoHint:          mode != ModePractice,
		Questions:       questions,
	}, nil
}

func (e *Engine) buildPracticeSet(subjectSkills []curriculum.Skill, progMap map[string]SkillProgress, introGear bool) []curriculum.Question {
	var knownSkills []curriculum.Skill
	var stretchSkills []curriculum.Skill
	knownSeen := map[string]bool{}
	for _, sk := range subjectSkills {
		p, ok := progMap[sk.ID]
		if ok && (p.PracticeCleared || p.SelfMastered) && p.MasteryState != StateRevengeNeeded {
			knownSkills = append(knownSkills, sk)
			knownSeen[sk.ID] = true
		} else {
			stretchSkills = append(stretchSkills, sk)
		}
	}

	if len(stretchSkills) == 0 {
		stretchSkills = append(stretchSkills, subjectSkills[len(subjectSkills)-1])
	}
	newSkill := stretchSkills[0]

	if len(knownSkills) < 2 {
		for _, sk := range subjectSkills {
			if sk.ID == newSkill.ID || knownSeen[sk.ID] {
				continue
			}
			knownSkills = append(knownSkills, sk)
			knownSeen[sk.ID] = true
			if len(knownSkills) >= 4 {
				break
			}
		}
	}

	set := make([]curriculum.Question, 0, 10)

	// Step 1: 10-second encounter
	encounterQ := e.pickQuestionForSkill(newSkill.ID, true, introGear)
	encounterQ.Role = "new_encounter"
	if encounterQ.Format == "handwriting" {
		if introGear {
			encounterQ.HandwritingGuide = "trace"
		} else {
			encounterQ.HandwritingGuide = "faint"
		}
	}
	set = append(set, encounterQ)

	// Step 2: Same-subject 2 spacer questions (different skills, never cross-subject)
	for i := 0; i < 2 && i < len(knownSkills); i++ {
		q := e.pickQuestionForSkill(knownSkills[i].ID, false, introGear)
		q.Role = "delayed_spacer"
		set = append(set, q)
	}

	// Step 3: Delayed no-hint recall (blank/faint handwriting when encounter was handwriting)
	recallQ := e.pickQuestionForSkill(newSkill.ID, encounterQ.Format == "handwriting", false)
	recallQ.Role = "delayed_recall"
	if recallQ.Format == "handwriting" {
		if introGear {
			recallQ.HandwritingGuide = "faint"
		} else {
			recallQ.HandwritingGuide = "blank"
		}
	}
	set = append(set, recallQ)

	// Step 4: Fill remaining slots to maintain 8:2 mix
	if len(knownSkills) > 0 {
		for len(set) < 10 {
			idx := (len(set) - 2) % len(knownSkills)
			q := e.pickQuestionForSkill(knownSkills[idx].ID, false, introGear)
			q.Role = "known_easy"
			if q.Format == "handwriting" && !introGear {
				q.HandwritingGuide = "faint"
			}
			set = append(set, q)
		}
	}

	return set
}

func (e *Engine) buildCrownTestSet(subjectSkills []curriculum.Skill, unitID string) []curriculum.Question {
	var targetSkills []curriculum.Skill
	if unitID != "" {
		if u, ok := e.repo.Unit(unitID); ok {
			for _, sid := range u.SkillIDs {
				if sk, ok := e.repo.Skill(sid); ok {
					targetSkills = append(targetSkills, sk)
				}
			}
		}
	}
	if len(targetSkills) == 0 {
		limit := min(5, len(subjectSkills))
		targetSkills = append(targetSkills, subjectSkills[:limit]...)
	}

	seen := make(map[string]bool, len(targetSkills))
	for _, sk := range targetSkills {
		seen[sk.ID] = true
	}
	for _, sk := range targetSkills {
		for _, peerID := range sk.ConfusionPeers {
			if seen[peerID] {
				continue
			}
			if peer, ok := e.repo.Skill(peerID); ok && peer.SubjectID == sk.SubjectID {
				targetSkills = append(targetSkills, peer)
				seen[peerID] = true
				if len(targetSkills) >= 6 {
					break
				}
			}
		}
		if len(targetSkills) >= 6 {
			break
		}
	}

	qs := make([]curriculum.Question, 0, len(targetSkills))
	for i, sk := range targetSkills {
		preferHW := sk.SubjectID == "japanese" && i%2 == 1
		q := e.pickQuestionForSkill(sk.ID, preferHW, false)
		q.Role = "crown_test"
		if q.Format == "handwriting" {
			q.HandwritingGuide = "blank"
		}
		q.Options = shuffleOptions(q.Options)
		qs = append(qs, q)
	}
	return shuffleQuestions(qs)
}

func (e *Engine) buildRevengeSet(subjectSkills []curriculum.Skill, progMap map[string]SkillProgress) []curriculum.Question {
	qs := make([]curriculum.Question, 0)
	for i, sk := range subjectSkills {
		if p, ok := progMap[sk.ID]; ok && p.MasteryState == StateRevengeNeeded {
			q := e.pickQuestionForSkill(sk.ID, sk.SubjectID == "japanese" && i%2 == 1, false)
			q.Role = "revenge"
			if q.Format == "handwriting" {
				q.HandwritingGuide = "blank"
			}
			qs = append(qs, q)
		}
	}
	if len(qs) == 0 && len(subjectSkills) > 0 {
		q := e.pickQuestionForSkill(subjectSkills[0].ID, false, false)
		q.Role = "revenge"
		qs = append(qs, q)
	}
	return qs
}

func (e *Engine) buildSurpriseMasterySet(subjectSkills []curriculum.Skill, progMap map[string]SkillProgress) []curriculum.Question {
	now := e.clock.Now()
	qs := make([]curriculum.Question, 0)
	for i, sk := range subjectSkills {
		p, ok := progMap[sk.ID]
		if !ok {
			continue
		}
		if p.MasteryState == StateCrownReady && p.NextReviewAt != nil && !now.Before(*p.NextReviewAt) {
			q := e.pickQuestionForSkill(sk.ID, sk.SubjectID == "japanese" && i%2 == 1, false)
			q.Role = "surprise_mastery"
			if q.Format == "handwriting" {
				q.HandwritingGuide = "blank"
			}
			qs = append(qs, q)
		}
	}
	return qs
}

func (e *Engine) pickQuestionForSkill(skillID string, preferHandwriting bool, introGear bool) curriculum.Question {
	qs := e.repo.QuestionsBySkill(skillID)
	if len(qs) == 0 {
		return curriculum.Question{}
	}
	if preferHandwriting {
		for _, q := range qs {
			if q.Format == "handwriting" {
				if introGear {
					q.HandwritingGuide = "trace"
				}
				return q
			}
		}
	}
	for _, q := range qs {
		if q.Format != "handwriting" {
			return q
		}
	}
	return qs[0]
}

func (e *Engine) RecordBatch(ctx context.Context, childID string, inputs []AttemptInput) ([]AttemptOutcome, int, error) {
	outcomes := make([]AttemptOutcome, 0, len(inputs))
	totalStones := 0
	now := e.clock.Now()

	for _, in := range inputs {
		clientEventID := in.ClientEventID
		if clientEventID == "" {
			clientEventID = newID("ev")
		} else {
			seen, err := e.store.HasAttemptByClientEventID(ctx, childID, clientEventID)
			if err != nil {
				return nil, 0, err
			}
			if seen {
				p, _, _ := e.store.GetProgress(ctx, childID, in.SkillID)
				outcomes = append(outcomes, AttemptOutcome{
					ClientEventID: clientEventID,
					SkillID:       in.SkillID,
					Accepted:      true,
					MasteryState:  p.MasteryState,
					Message:       "きろくずみ",
				})
				continue
			}
		}

		mode := SessionMode(in.Mode)
		isTestMode := mode == ModeCrownTest || mode == ModeRevenge || mode == ModeSurpriseMastery
		ignoredRapid := (isTestMode && in.ResponseMs < MinValidTestResponseMs) ||
			(mode == ModePractice && in.ResponseMs < minPracticeResponseMs)

		answeredAt := in.AnsweredAt
		if answeredAt.IsZero() || answeredAt.After(now) {
			answeredAt = now
		}

		expectedID := in.ExpectedID
		diffTag := in.DifficultyTag
		discoveryType := ""
		isCorrect := in.IsCorrect
		if q, ok := e.repo.Question(in.QuestionID); ok {
			expectedID = q.AnswerID
			if diffTag == "" {
				diffTag = q.DifficultyTag
			}
			if q.Discovery != nil {
				discoveryType = q.Discovery.Type
			}
			if q.Format != "handwriting" {
				isCorrect = in.SelectedID == q.AnswerID
			}
		}

		rec := AttemptRecord{
			ID:                 newID("att"),
			ClientEventID:      clientEventID,
			ChildID:            childID,
			SessionID:          in.SessionID,
			QuestionID:         in.QuestionID,
			SkillID:            in.SkillID,
			SubjectID:          in.SubjectID,
			Mode:               in.Mode,
			SelectedID:         in.SelectedID,
			ExpectedID:         expectedID,
			IsCorrect:          isCorrect && !ignoredRapid,
			ResponseMs:         in.ResponseMs,
			UsedHint:           in.UsedHint,
			IgnoredRapidTap:    ignoredRapid,
			DiscoveryCompleted: in.DiscoveryCompleted,
			DifficultyTag:      diffTag,
			HandwritingID:      in.HandwritingID,
			AnsweredAt:         answeredAt,
		}
		if err := e.store.InsertAttempt(ctx, rec); err != nil {
			return nil, 0, err
		}

		prog, exists, err := e.store.GetProgress(ctx, childID, in.SkillID)
		if err != nil {
			return nil, 0, err
		}
		if !exists {
			prog = SkillProgress{
				ChildID:      childID,
				SkillID:      in.SkillID,
				SubjectID:    in.SubjectID,
				MasteryState: StateNew,
			}
		}

		if ignoredRapid {
			outcomes = append(outcomes, AttemptOutcome{
				ClientEventID:   clientEventID,
				SkillID:         in.SkillID,
				Accepted:        false,
				IgnoredRapidTap: true,
				MasteryState:    prog.MasteryState,
				Message:         "じっくり みて から えらぼうね！",
			})
			continue
		}

		prog.LastPracticedAt = &answeredAt
		outcome := AttemptOutcome{
			ClientEventID: clientEventID,
			SkillID:       in.SkillID,
			Accepted:      true,
		}

		if !isCorrect {
			prog.ConsecutiveMisses++
			prog.MasteryState = StateRevengeNeeded
			prog.SelfMastered = false
			outcome.NeedsDiscovery = true
			if prog.ConsecutiveMisses >= RetreatMissThreshold {
				outcome.GracefulRetreat = true
				outcome.Message = "きょうは ここまで よく がんばったね！あしたの リベンジに しよう！"
			} else {
				outcome.Message = "おしい！ひみつの こうりゃく タイムで みつけてみよう！"
			}
			e.ensureOpenCycle(ctx, childID, in.SkillID, discoveryType, answeredAt)
		} else {
			prog.ConsecutiveMisses = 0
			switch mode {
			case ModePractice:
				if in.UsedHint {
					if prog.MasteryState == StateNew {
						prog.MasteryState = StatePracticing
					}
					outcome.StonesAwarded = RewardPracticeStones
					outcome.Message = "なぞり じょうず！つぎは ノーヒントで ためしてみよう！"
				} else {
					prog.PracticeCleared = true
					if prog.MasteryState == StateNew || prog.MasteryState == StatePracticing {
						prog.MasteryState = StateProvisional
					}
					outcome.StonesAwarded = RewardPracticeStones
					outcome.Message = "やったね！かりクリア🌱"
				}
			case ModeCrownTest:
				if in.UsedHint {
					if prog.MasteryState == StateNew {
						prog.MasteryState = StatePracticing
					}
					outcome.StonesAwarded = RewardPracticeStones
					outcome.Message = "ヒントありクリア！つぎは ノーヒントに チャレンジしよう！"
				} else {
					prog.PracticeCleared = true
					nextRev := answeredAt.Add(DelayedReviewWaitDuration)
					prog.NextReviewAt = &nextRev
					if prog.MasteryState != StateMastered {
						prog.MasteryState = StateCrownReady
					}
					outcome.StonesAwarded = RewardCrownTestStones
					outcome.Message = "すごい！おうかん チャレンジ とっぱ👑"
				}
			case ModeRevenge:
				if in.UsedHint || !in.DiscoveryCompleted {
					outcome.NeedsDiscovery = !in.DiscoveryCompleted
					outcome.StonesAwarded = 0
					outcome.Message = "ひみつの こうりゃく タイムの あとに ノーヒントで リベンジしよう！"
				} else {
					prog.PracticeCleared = true
					nextRev := answeredAt.Add(DelayedReviewWaitDuration)
					prog.NextReviewAt = &nextRev
					prog.MasteryState = StateCrownReady
					outcome.StonesAwarded = RewardRevengeStones
					outcome.Message = "リベンジ だいせいこう！ボーナス ゲット👑"
					e.markLatestCycleRevenge(ctx, childID, in.SkillID, answeredAt)
				}
			case ModeSurpriseMastery:
				isEligible := prog.MasteryState == StateCrownReady && prog.NextReviewAt != nil && !answeredAt.Before(*prog.NextReviewAt)
				isFastEnough := in.ResponseMs <= SurpriseMasteryFastMs
				if !in.UsedHint && isEligible && isFastEnough {
					prog.PracticeCleared = true
					prog.SelfMastered = true
					prog.MasteryState = StateMastered
					prog.NextReviewAt = nil
					outcome.StonesAwarded = RewardSurpriseMasteryStones
					outcome.Message = "そくとう マスター かくてい👑 ちょうレア ボーナス！"
					e.markLatestCycleMastered(ctx, childID, in.SkillID, answeredAt)
				} else {
					if prog.MasteryState == StateCrownReady {
						nextRev := answeredAt.Add(DelayedReviewWaitDuration)
						prog.NextReviewAt = &nextRev
					}
					outcome.StonesAwarded = RewardPracticeStones
					outcome.Message = "せいかい！つぎの ぬきうちで マスターめざそう！"
				}
			}
		}

		if err := e.store.UpsertProgress(ctx, prog); err != nil {
			return nil, 0, err
		}
		outcome.MasteryState = prog.MasteryState
		totalStones += outcome.StonesAwarded
		outcomes = append(outcomes, outcome)
	}

	return outcomes, totalStones, nil
}

func (e *Engine) SaveHandwriting(ctx context.Context, rec HandwritingRecord) error {
	return e.store.InsertHandwriting(ctx, rec)
}

func (e *Engine) ensureOpenCycle(ctx context.Context, childID, skillID, discoveryType string, at time.Time) {
	cycles, err := e.store.ListCycles(ctx, childID)
	if err == nil {
		for _, c := range cycles {
			if c.SkillID == skillID && !c.RevengePassed {
				return
			}
		}
	}
	_ = e.store.UpsertCycle(ctx, PDCACycle{
		ID:            newID("pdca"),
		ChildID:       childID,
		SkillID:       skillID,
		DiscoveryType: discoveryType,
		StumbledAt:    at,
	})
}

func (e *Engine) markLatestCycleRevenge(ctx context.Context, childID, skillID string, at time.Time) {
	cycles, err := e.store.ListCycles(ctx, childID)
	if err != nil {
		return
	}
	for _, c := range cycles {
		if c.SkillID == skillID && !c.RevengePassed {
			c.DiscoveryCompletedAt = &at
			c.RevengePassed = true
			c.RevengePassedAt = &at
			_ = e.store.UpsertCycle(ctx, c)
			return
		}
	}
}

func (e *Engine) markLatestCycleMastered(ctx context.Context, childID, skillID string, at time.Time) {
	cycles, err := e.store.ListCycles(ctx, childID)
	if err != nil {
		return
	}
	for _, c := range cycles {
		if c.SkillID == skillID && c.MasteredAt == nil {
			c.MasteredAt = &at
			_ = e.store.UpsertCycle(ctx, c)
			return
		}
	}
}

func shuffleOptions(opts []curriculum.QuestionOption) []curriculum.QuestionOption {
	out := append([]curriculum.QuestionOption(nil), opts...)
	for i := len(out) - 1; i > 0; i-- {
		j := cryptoRandInt(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func shuffleQuestions(qs []curriculum.Question) []curriculum.Question {
	out := append([]curriculum.Question(nil), qs...)
	for i := len(out) - 1; i > 0; i-- {
		j := cryptoRandInt(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func cryptoRandInt(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}

func newID(prefix string) string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return prefix + "_" + hex.EncodeToString(b)
}
