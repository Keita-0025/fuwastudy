package pdca

import (
	"context"
	"fmt"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

const minPracticeResponseMs = 300

type Clock interface {
	Now() time.Time
}

type Randomizer interface {
	Intn(n int) int
	NewID(prefix string) string
}

type Engine struct {
	repo  *curriculum.Repository
	store Store
	clock Clock
	rng   Randomizer
}

func NewEngine(repo *curriculum.Repository, store Store, clock Clock, rng Randomizer) *Engine {
	return &Engine{repo: repo, store: store, clock: clock, rng: rng}
}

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

func (e *Engine) MasteredSkillCount(ctx context.Context, childID string) (int, error) {
	list, err := e.store.ListProgress(ctx, childID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, p := range list {
		if p.SelfMastered {
			count++
		}
	}
	return count, nil
}

func (e *Engine) RevengeSuccessCount(ctx context.Context, childID string) (int, error) {
	cycles, err := e.store.ListCycles(ctx, childID)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, c := range cycles {
		if c.RevengePassed {
			count++
		}
	}
	return count, nil
}

func IsDueForSurpriseMastery(p SkillProgress, now time.Time, learningDayFn func(time.Time) string) bool {
	if p.MasteryState != StateCrownReady || p.NextReviewAt == nil {
		return false
	}
	if learningDayFn != nil {
		return learningDayFn(now) >= learningDayFn(*p.NextReviewAt)
	}
	return !now.Before(*p.NextReviewAt)
}

func (e *Engine) StartSession(ctx context.Context, childID string, startedAt time.Time, subjectID, unitID string, mode SessionMode) (PlaySession, error) {
	return e.StartSessionForDay(ctx, childID, startedAt, subjectID, unitID, mode, nil)
}

func (e *Engine) StartSessionForDay(ctx context.Context, childID string, startedAt time.Time, subjectID, unitID string, mode SessionMode, learningDayFn func(time.Time) string) (PlaySession, error) {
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
		questions = e.buildSurpriseMasterySet(subjectSkills, progMap, learningDayFn)
	default:
		return PlaySession{}, fmt.Errorf("unsupported mode: %s", mode)
	}
	if questions == nil {
		questions = []curriculum.Question{}
	}

	return PlaySession{
		SessionID:       e.rng.NewID("sess"),
		SubjectID:       subjectID,
		UnitID:          unitID,
		Mode:            mode,
		IntroGearActive: introGear,
		NoHint:          mode != ModePractice,
		Questions:       questions,
	}, nil
}

func (e *Engine) buildPracticeSet(subjectSkills []curriculum.Skill, progMap map[string]SkillProgress, introGear bool) []curriculum.Question {
	newSkill, knownSkills := partitionPracticeSkills(subjectSkills, progMap)
	set := make([]curriculum.Question, 0, 10)

	encounterQ := e.buildPracticeEncounter(newSkill.ID, introGear)
	set = append(set, encounterQ)

	for i := 0; i < 2 && i < len(knownSkills); i++ {
		q := e.pickQuestionForSkill(knownSkills[i].ID, false, introGear)
		q.Role = "delayed_spacer"
		set = append(set, q)
	}

	recallQ := e.buildPracticeRecall(newSkill.ID, encounterQ.Format == "handwriting", introGear)
	set = append(set, recallQ)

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

func partitionPracticeSkills(subjectSkills []curriculum.Skill, progMap map[string]SkillProgress) (curriculum.Skill, []curriculum.Skill) {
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
	return newSkill, knownSkills
}

func (e *Engine) buildPracticeEncounter(skillID string, introGear bool) curriculum.Question {
	q := e.pickQuestionForSkill(skillID, true, introGear)
	q.Role = "new_encounter"
	if q.Format == "handwriting" {
		if introGear {
			q.HandwritingGuide = "trace"
		} else {
			q.HandwritingGuide = "faint"
		}
	}
	return q
}

func (e *Engine) buildPracticeRecall(skillID string, preferHandwriting, introGear bool) curriculum.Question {
	q := e.pickQuestionForSkill(skillID, preferHandwriting, false)
	q.Role = "delayed_recall"
	if q.Format == "handwriting" {
		if introGear {
			q.HandwritingGuide = "faint"
		} else {
			q.HandwritingGuide = "blank"
		}
	}
	return q
}

func (e *Engine) buildCrownTestSet(subjectSkills []curriculum.Skill, unitID string) []curriculum.Question {
	targetSkills := e.selectCrownTargetSkills(subjectSkills, unitID)
	targetSkills = e.appendConfusionPeers(targetSkills, 6)

	qs := make([]curriculum.Question, 0, len(targetSkills))
	for i, sk := range targetSkills {
		preferHW := sk.SubjectID == "japanese" && i%2 == 1
		q := e.pickQuestionForSkill(sk.ID, preferHW, false)
		q.Role = "crown_test"
		if q.Format == "handwriting" {
			q.HandwritingGuide = "blank"
		}
		q.Options = e.shuffleOptions(q.Options)
		qs = append(qs, q)
	}
	return e.shuffleQuestions(qs)
}

func (e *Engine) selectCrownTargetSkills(subjectSkills []curriculum.Skill, unitID string) []curriculum.Skill {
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
	return targetSkills
}

func (e *Engine) appendConfusionPeers(targetSkills []curriculum.Skill, maxCount int) []curriculum.Skill {
	seen := make(map[string]bool, len(targetSkills))
	for _, sk := range targetSkills {
		seen[sk.ID] = true
	}
	for _, sk := range targetSkills {
		for _, peerID := range sk.ConfusionPeers {
			if len(targetSkills) >= maxCount {
				return targetSkills
			}
			if seen[peerID] {
				continue
			}
			if peer, ok := e.repo.Skill(peerID); ok && peer.SubjectID == sk.SubjectID {
				targetSkills = append(targetSkills, peer)
				seen[peerID] = true
			}
		}
	}
	return targetSkills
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

func (e *Engine) buildSurpriseMasterySet(subjectSkills []curriculum.Skill, progMap map[string]SkillProgress, learningDayFn func(time.Time) string) []curriculum.Question {
	now := e.clock.Now()
	qs := make([]curriculum.Question, 0)
	for i, sk := range subjectSkills {
		p, ok := progMap[sk.ID]
		if !ok {
			continue
		}
		if IsDueForSurpriseMastery(p, now, learningDayFn) {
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
	return e.RecordBatchForDay(ctx, childID, inputs, nil, nil)
}

func (e *Engine) RecordBatchForDay(ctx context.Context, childID string, inputs []AttemptInput, learningDayFn func(time.Time) string, nextReviewFn func(time.Time) time.Time) ([]AttemptOutcome, int, error) {
	outcomes := make([]AttemptOutcome, 0, len(inputs))
	totalStones := 0
	now := e.clock.Now()

	for _, in := range inputs {
		outcome, err := e.recordSingleAttempt(ctx, childID, in, now, learningDayFn, nextReviewFn)
		if err != nil {
			return nil, 0, err
		}
		totalStones += outcome.StonesAwarded
		outcomes = append(outcomes, outcome)
	}

	return outcomes, totalStones, nil
}

type evaluatedAttempt struct {
	expectedID    string
	difficultyTag string
	discoveryType string
	isCorrect     bool
	ignoredRapid  bool
	answeredAt    time.Time
}

func (e *Engine) recordSingleAttempt(ctx context.Context, childID string, in AttemptInput, now time.Time, learningDayFn func(time.Time) string, nextReviewFn func(time.Time) time.Time) (AttemptOutcome, error) {
	clientEventID, dupOutcome, isDup, err := e.resolveClientEvent(ctx, childID, in)
	if err != nil || isDup {
		return dupOutcome, err
	}

	ev := e.evaluateAttemptInput(in, now)
	rec := AttemptRecord{
		ID:                 e.rng.NewID("att"),
		ClientEventID:      clientEventID,
		ChildID:            childID,
		SessionID:          in.SessionID,
		QuestionID:         in.QuestionID,
		SkillID:            in.SkillID,
		SubjectID:          in.SubjectID,
		Mode:               in.Mode,
		SelectedID:         in.SelectedID,
		ExpectedID:         ev.expectedID,
		IsCorrect:          ev.isCorrect && !ev.ignoredRapid,
		ResponseMs:         in.ResponseMs,
		UsedHint:           in.UsedHint,
		IgnoredRapidTap:    ev.ignoredRapid,
		DiscoveryCompleted: in.DiscoveryCompleted,
		DifficultyTag:      ev.difficultyTag,
		HandwritingID:      in.HandwritingID,
		AnsweredAt:         ev.answeredAt,
	}
	if err := e.store.InsertAttempt(ctx, rec); err != nil {
		return AttemptOutcome{}, err
	}

	prog, err := e.loadOrInitProgress(ctx, childID, in.SkillID, in.SubjectID)
	if err != nil {
		return AttemptOutcome{}, err
	}

	if ev.ignoredRapid {
		return AttemptOutcome{
			ClientEventID:   clientEventID,
			SkillID:         in.SkillID,
			Accepted:        false,
			IgnoredRapidTap: true,
			MasteryState:    prog.MasteryState,
			Message:         "じっくり みて から えらぼうね！",
		}, nil
	}

	prog.LastPracticedAt = &ev.answeredAt
	outcome := AttemptOutcome{
		ClientEventID: clientEventID,
		SkillID:       in.SkillID,
		Accepted:      true,
	}

	if !ev.isCorrect {
		e.applyIncorrectAttempt(ctx, childID, in.SkillID, ev.discoveryType, ev.answeredAt, &prog, &outcome)
	} else {
		e.applyCorrectAttempt(ctx, childID, in, ev.answeredAt, learningDayFn, nextReviewFn, &prog, &outcome)
	}

	if err := e.store.UpsertProgress(ctx, prog); err != nil {
		return AttemptOutcome{}, err
	}
	outcome.MasteryState = prog.MasteryState
	return outcome, nil
}

func (e *Engine) resolveClientEvent(ctx context.Context, childID string, in AttemptInput) (string, AttemptOutcome, bool, error) {
	if in.ClientEventID == "" {
		return e.rng.NewID("ev"), AttemptOutcome{}, false, nil
	}
	seen, err := e.store.HasAttemptByClientEventID(ctx, childID, in.ClientEventID)
	if err != nil || !seen {
		return in.ClientEventID, AttemptOutcome{}, false, err
	}
	p, _, err := e.store.GetProgress(ctx, childID, in.SkillID)
	if err != nil {
		return "", AttemptOutcome{}, false, err
	}
	return in.ClientEventID, AttemptOutcome{
		ClientEventID: in.ClientEventID,
		SkillID:       in.SkillID,
		Accepted:      true,
		MasteryState:  p.MasteryState,
		Message:       "きろくずみ",
	}, true, nil
}

func (e *Engine) evaluateAttemptInput(in AttemptInput, now time.Time) evaluatedAttempt {
	mode := SessionMode(in.Mode)
	isTestMode := mode == ModeCrownTest || mode == ModeRevenge || mode == ModeSurpriseMastery
	ignoredRapid := (isTestMode && in.ResponseMs < MinValidTestResponseMs) ||
		(mode == ModePractice && in.ResponseMs < minPracticeResponseMs)

	answeredAt := in.AnsweredAt
	if answeredAt.IsZero() || answeredAt.After(now) {
		answeredAt = now
	}

	ev := evaluatedAttempt{
		expectedID:    in.ExpectedID,
		difficultyTag: in.DifficultyTag,
		isCorrect:     in.IsCorrect,
		ignoredRapid:  ignoredRapid,
		answeredAt:    answeredAt,
	}
	if q, ok := e.repo.Question(in.QuestionID); ok {
		ev.expectedID = q.AnswerID
		if ev.difficultyTag == "" {
			ev.difficultyTag = q.DifficultyTag
		}
		if q.Discovery != nil {
			ev.discoveryType = q.Discovery.Type
		}
		if q.Format != "handwriting" {
			ev.isCorrect = in.SelectedID == q.AnswerID
		}
	}
	return ev
}

func (e *Engine) loadOrInitProgress(ctx context.Context, childID, skillID, subjectID string) (SkillProgress, error) {
	prog, exists, err := e.store.GetProgress(ctx, childID, skillID)
	if err != nil {
		return SkillProgress{}, err
	}
	if !exists {
		return SkillProgress{
			ChildID:      childID,
			SkillID:      skillID,
			SubjectID:    subjectID,
			MasteryState: StateNew,
		}, nil
	}
	return prog, nil
}

func (e *Engine) applyIncorrectAttempt(ctx context.Context, childID, skillID, discoveryType string, answeredAt time.Time, prog *SkillProgress, outcome *AttemptOutcome) {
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
	e.ensureOpenCycle(ctx, childID, skillID, discoveryType, answeredAt)
}

func (e *Engine) applyCorrectAttempt(ctx context.Context, childID string, in AttemptInput, answeredAt time.Time, learningDayFn func(time.Time) string, nextReviewFn func(time.Time) time.Time, prog *SkillProgress, outcome *AttemptOutcome) {
	prog.ConsecutiveMisses = 0
	switch SessionMode(in.Mode) {
	case ModePractice:
		applyPracticeSuccess(in.UsedHint, prog, outcome)
	case ModeCrownTest:
		applyCrownTestSuccess(in.UsedHint, answeredAt, nextReviewFn, prog, outcome)
	case ModeRevenge:
		e.applyRevengeSuccess(ctx, childID, in, answeredAt, nextReviewFn, prog, outcome)
	case ModeSurpriseMastery:
		e.applySurpriseMasterySuccess(ctx, childID, in, answeredAt, learningDayFn, nextReviewFn, prog, outcome)
	default:
	}
}

func applyPracticeSuccess(usedHint bool, prog *SkillProgress, outcome *AttemptOutcome) {
	if usedHint {
		if prog.MasteryState == StateNew {
			prog.MasteryState = StatePracticing
		}
		outcome.StonesAwarded = RewardPracticeStones
		outcome.PracticeStoneCapped = true
		outcome.Message = "なぞり じょうず！つぎは ノーヒントで ためしてみよう！"
		return
	}
	prog.PracticeCleared = true
	if prog.MasteryState == StateNew || prog.MasteryState == StatePracticing {
		prog.MasteryState = StateProvisional
	}
	outcome.StonesAwarded = RewardPracticeStones
	outcome.PracticeStoneCapped = true
	outcome.Message = "やったね！かりクリア🌱"
}

func computeNextReviewAt(answeredAt time.Time, nextReviewFn func(time.Time) time.Time) time.Time {
	if nextReviewFn != nil {
		return nextReviewFn(answeredAt)
	}
	return answeredAt.Add(DelayedReviewWaitDuration)
}

func applyCrownTestSuccess(usedHint bool, answeredAt time.Time, nextReviewFn func(time.Time) time.Time, prog *SkillProgress, outcome *AttemptOutcome) {
	if usedHint {
		if prog.MasteryState == StateNew {
			prog.MasteryState = StatePracticing
		}
		outcome.StonesAwarded = RewardPracticeStones
		outcome.PracticeStoneCapped = true
		outcome.Message = "ヒントありクリア！つぎは ノーヒントに チャレンジしよう！"
		return
	}
	prog.PracticeCleared = true
	nextRev := computeNextReviewAt(answeredAt, nextReviewFn)
	prog.NextReviewAt = &nextRev
	if prog.MasteryState != StateMastered {
		prog.MasteryState = StateCrownReady
	}
	outcome.StonesAwarded = RewardCrownTestStones
	outcome.Message = "すごい！おうかん チャレンジ とっぱ👑"
}

func (e *Engine) applyRevengeSuccess(ctx context.Context, childID string, in AttemptInput, answeredAt time.Time, nextReviewFn func(time.Time) time.Time, prog *SkillProgress, outcome *AttemptOutcome) {
	if in.UsedHint || !in.DiscoveryCompleted {
		outcome.NeedsDiscovery = !in.DiscoveryCompleted
		outcome.StonesAwarded = 0
		outcome.Message = "ひみつの こうりゃく タイムの あとに ノーヒントで リベンジしよう！"
		return
	}
	prog.PracticeCleared = true
	nextRev := computeNextReviewAt(answeredAt, nextReviewFn)
	prog.NextReviewAt = &nextRev
	prog.MasteryState = StateCrownReady
	outcome.StonesAwarded = RewardRevengeStones
	outcome.Message = "リベンジ だいせいこう！ボーナス ゲット👑"
	e.markLatestCycleRevenge(ctx, childID, in.SkillID, answeredAt)
}

func (e *Engine) applySurpriseMasterySuccess(ctx context.Context, childID string, in AttemptInput, answeredAt time.Time, learningDayFn func(time.Time) string, nextReviewFn func(time.Time) time.Time, prog *SkillProgress, outcome *AttemptOutcome) {
	isEligible := IsDueForSurpriseMastery(*prog, answeredAt, learningDayFn)
	isFastEnough := in.ResponseMs <= SurpriseMasteryFastMs
	if !in.UsedHint && isEligible && isFastEnough {
		prog.PracticeCleared = true
		prog.SelfMastered = true
		prog.MasteryState = StateMastered
		prog.NextReviewAt = nil
		outcome.StonesAwarded = RewardSurpriseMasteryStones
		outcome.Message = "そくとう マスター かくてい👑 ちょうレア ボーナス！"
		e.markLatestCycleMastered(ctx, childID, in.SkillID, answeredAt)
		return
	}
	if prog.MasteryState == StateCrownReady {
		nextRev := computeNextReviewAt(answeredAt, nextReviewFn)
		prog.NextReviewAt = &nextRev
	}
	outcome.StonesAwarded = RewardPracticeStones
	outcome.PracticeStoneCapped = true
	outcome.Message = "せいかい！つぎの ぬきうちで マスターめざそう！"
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
		ID:            e.rng.NewID("pdca"),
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

func (e *Engine) shuffleOptions(opts []curriculum.QuestionOption) []curriculum.QuestionOption {
	out := append([]curriculum.QuestionOption(nil), opts...)
	for i := len(out) - 1; i > 0; i-- {
		j := e.rng.Intn(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}

func (e *Engine) shuffleQuestions(qs []curriculum.Question) []curriculum.Question {
	out := append([]curriculum.Question(nil), qs...)
	for i := len(out) - 1; i > 0; i-- {
		j := e.rng.Intn(i + 1)
		out[i], out[j] = out[j], out[i]
	}
	return out
}
