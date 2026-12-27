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

	resolvedUnitID, err := e.validateRequestedUnit(subjectID, unitID, mode, progMap)
	if err != nil {
		return PlaySession{}, err
	}

	var hist recentAttemptHistory
	if mode != ModePractice {
		attempts, listErr := e.store.ListAttempts(ctx, childID)
		if listErr != nil {
			return PlaySession{}, listErr
		}
		hist = buildRecentAttemptHistory(e.repo, attempts)
	}

	var questions []curriculum.Question
	switch mode {
	case ModePractice:
		questions = e.buildPracticeSetForUnit(subjectSkills, resolvedUnitID, progMap, introGear)
	case ModeCrownTest:
		questions = e.buildCrownTestSet(subjectSkills, resolvedUnitID, progMap, hist)
	case ModeRevenge:
		questions = e.buildRevengeSet(subjectSkills, progMap, hist)
	case ModeSurpriseMastery:
		questions = e.buildSurpriseMasterySet(subjectSkills, progMap, learningDayFn, hist)
	default:
		return PlaySession{}, fmt.Errorf("unsupported mode: %s", mode)
	}
	if questions == nil {
		questions = []curriculum.Question{}
	}

	return PlaySession{
		SessionID:       e.rng.NewID("sess"),
		SubjectID:       subjectID,
		UnitID:          resolvedUnitID,
		Mode:            mode,
		IntroGearActive: introGear,
		NoHint:          mode != ModePractice,
		Questions:       questions,
	}, nil
}

func (e *Engine) validateRequestedUnit(subjectID, unitID string, mode SessionMode, progMap map[string]SkillProgress) (string, error) {
	if unitID == "" {
		if mode == ModeCrownTest {
			return e.defaultUnlockedUnitID(subjectID, progMap), nil
		}
		return "", nil
	}
	u, ok := e.repo.Unit(unitID)
	if !ok || u.SubjectID != subjectID {
		return "", fmt.Errorf("unknown unit %s for subject %s", unitID, subjectID)
	}
	stage, found := FindUnitStage(e.repo.Units(), progMap, unitID)
	if !found || !stage.Unlocked {
		return "", fmt.Errorf("unit %s is locked", unitID)
	}
	return unitID, nil
}

func (e *Engine) defaultUnlockedUnitID(subjectID string, progMap map[string]SkillProgress) string {
	lastUnlocked := ""
	for _, st := range EvaluateUnitStages(e.repo.Units(), progMap) {
		if st.SubjectID != subjectID || !st.Unlocked {
			continue
		}
		lastUnlocked = st.ID
		if !st.BossCleared {
			return st.ID
		}
	}
	return lastUnlocked
}

func (e *Engine) buildPracticeEncounter(skillID string, introGear bool) curriculum.Question {
	q := curriculum.NormalizeQuestion(e.pickQuestionForSkill(skillID, true, introGear))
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
	q := curriculum.NormalizeQuestion(e.pickQuestionForSkill(skillID, preferHandwriting, false))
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

func (e *Engine) buildCrownTestSet(subjectSkills []curriculum.Skill, unitID string, progMap map[string]SkillProgress, hist recentAttemptHistory) []curriculum.Question {
	targetSkills := e.selectCrownTargetSkills(subjectSkills, unitID)
	targetSkills = e.appendConfusionPeers(targetSkills, max(6, len(targetSkills)), progMap)

	usedIDs := make(map[string]bool, len(targetSkills))
	usedPrompts := make(map[string]bool, len(targetSkills))
	qs := make([]curriculum.Question, 0, len(targetSkills))
	for i, sk := range targetSkills {
		preferHW := sk.SubjectID == "japanese" && i%2 == 1
		q := e.selectDynamicQuestion(sk.ID, ModeCrownTest, preferHW, hist, usedIDs, usedPrompts)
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

func (e *Engine) appendConfusionPeers(targetSkills []curriculum.Skill, maxCount int, progMap map[string]SkillProgress) []curriculum.Skill {
	unlockedUnits := make(map[string]bool)
	for _, st := range EvaluateUnitStages(e.repo.Units(), progMap) {
		if st.Unlocked {
			unlockedUnits[st.ID] = true
		}
	}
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
			if peer, ok := e.repo.Skill(peerID); ok && peer.SubjectID == sk.SubjectID && unlockedUnits[peer.UnitID] {
				targetSkills = append(targetSkills, peer)
				seen[peerID] = true
			}
		}
	}
	return targetSkills
}

func (e *Engine) buildRevengeSet(subjectSkills []curriculum.Skill, progMap map[string]SkillProgress, hist recentAttemptHistory) []curriculum.Question {
	usedIDs := make(map[string]bool)
	usedPrompts := make(map[string]bool)
	qs := make([]curriculum.Question, 0)
	for i, sk := range subjectSkills {
		if p, ok := progMap[sk.ID]; ok && p.MasteryState == StateRevengeNeeded {
			q := e.selectDynamicQuestion(sk.ID, ModeRevenge, sk.SubjectID == "japanese" && i%2 == 1, hist, usedIDs, usedPrompts)
			qs = append(qs, q)
		}
	}
	if len(qs) == 0 && len(subjectSkills) > 0 {
		q := e.selectDynamicQuestion(subjectSkills[0].ID, ModeRevenge, false, hist, usedIDs, usedPrompts)
		qs = append(qs, q)
	}
	return e.shuffleQuestions(qs)
}

func (e *Engine) buildSurpriseMasterySet(subjectSkills []curriculum.Skill, progMap map[string]SkillProgress, learningDayFn func(time.Time) string, hist recentAttemptHistory) []curriculum.Question {
	now := e.clock.Now()
	usedIDs := make(map[string]bool)
	usedPrompts := make(map[string]bool)
	qs := make([]curriculum.Question, 0)
	for i, sk := range subjectSkills {
		p, ok := progMap[sk.ID]
		if !ok {
			continue
		}
		if IsDueForSurpriseMastery(p, now, learningDayFn) {
			q := e.selectDynamicQuestion(sk.ID, ModeSurpriseMastery, sk.SubjectID == "japanese" && i%2 == 1, hist, usedIDs, usedPrompts)
			qs = append(qs, q)
		}
	}
	return e.shuffleQuestions(qs)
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
				return curriculum.NormalizeQuestion(q)
			}
		}
	}
	for _, q := range qs {
		if q.Format != "handwriting" {
			return curriculum.NormalizeQuestion(q)
		}
	}
	return curriculum.NormalizeQuestion(qs[0])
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

func (e *Engine) recordSingleAttempt(ctx context.Context, childID string, in AttemptInput, now time.Time, learningDayFn func(time.Time) string, nextReviewFn func(time.Time) time.Time) (AttemptOutcome, error) {
	clientEventID, dupOutcome, isDup, err := e.resolveClientEvent(ctx, childID, in)
	if err != nil || isDup {
		return dupOutcome, err
	}

	ev, err := e.evaluateAttemptInput(ctx, childID, in, now)
	if err != nil {
		return AttemptOutcome{}, err
	}
	if !ev.valid {
		return AttemptOutcome{
			ClientEventID: clientEventID,
			SkillID:       in.SkillID,
			Accepted:      false,
			Message:       "もんだいじょうほうが ふせいです",
		}, nil
	}

	in.SkillID = ev.skillID
	in.SubjectID = ev.subjectID
	in.UsedHint = ev.usedHint

	rec := AttemptRecord{
		ID:                 e.rng.NewID("att"),
		ClientEventID:      clientEventID,
		ChildID:            childID,
		SessionID:          in.SessionID,
		QuestionID:         in.QuestionID,
		SkillID:            ev.skillID,
		SubjectID:          ev.subjectID,
		Mode:               in.Mode,
		SelectedID:         in.SelectedID,
		ExpectedID:         ev.expectedID,
		IsCorrect:          ev.isCorrect && !ev.ignoredRapid,
		ResponseMs:         in.ResponseMs,
		UsedHint:           ev.usedHint,
		IgnoredRapidTap:    ev.ignoredRapid,
		DiscoveryCompleted: in.DiscoveryCompleted,
		DifficultyTag:      ev.difficultyTag,
		HandwritingID:      in.HandwritingID,
		AnsweredAt:         ev.answeredAt,
	}
	if err := e.store.InsertAttempt(ctx, rec); err != nil {
		return AttemptOutcome{}, err
	}

	prog, err := e.loadOrInitProgress(ctx, childID, ev.skillID, ev.subjectID)
	if err != nil {
		return AttemptOutcome{}, err
	}

	if ev.ignoredRapid {
		return AttemptOutcome{
			ClientEventID:   clientEventID,
			SkillID:         ev.skillID,
			Accepted:        false,
			IgnoredRapidTap: true,
			MasteryState:    prog.MasteryState,
			Message:         "じっくり みて から えらぼうね！",
		}, nil
	}

	prog.LastPracticedAt = &ev.answeredAt
	outcome := AttemptOutcome{
		ClientEventID: clientEventID,
		SkillID:       ev.skillID,
		Accepted:      true,
	}

	if !ev.isCorrect {
		e.applyIncorrectAttempt(ctx, childID, ev.skillID, ev.discoveryType, ev.answeredAt, &prog, &outcome)
	} else {
		e.applyCorrectAttempt(ctx, childID, in, ev, learningDayFn, nextReviewFn, &prog, &outcome)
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

func (e *Engine) applyCorrectAttempt(ctx context.Context, childID string, in AttemptInput, ev evaluatedAttempt, learningDayFn func(time.Time) string, nextReviewFn func(time.Time) time.Time, prog *SkillProgress, outcome *AttemptOutcome) {
	prog.ConsecutiveMisses = 0
	switch SessionMode(in.Mode) {
	case ModePractice:
		applyPracticeSuccess(in.UsedHint, prog, outcome)
	case ModeCrownTest:
		applyCrownTestSuccess(in.UsedHint, ev.answeredAt, nextReviewFn, prog, outcome)
	case ModeRevenge:
		e.applyRevengeSuccess(ctx, childID, in, ev.answeredAt, nextReviewFn, prog, outcome)
	case ModeSurpriseMastery:
		e.applySurpriseMasterySuccess(ctx, childID, in, ev, learningDayFn, nextReviewFn, prog, outcome)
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

func (e *Engine) applySurpriseMasterySuccess(ctx context.Context, childID string, in AttemptInput, ev evaluatedAttempt, learningDayFn func(time.Time) string, nextReviewFn func(time.Time) time.Time, prog *SkillProgress, outcome *AttemptOutcome) {
	targetMs := ev.targetResponseMs
	if targetMs <= 0 {
		targetMs = SurpriseMasteryFastMs
	}
	isEligible := IsDueForSurpriseMastery(*prog, ev.answeredAt, learningDayFn)
	isFastEnough := in.ResponseMs <= targetMs
	if !in.UsedHint && isEligible && isFastEnough {
		prog.PracticeCleared = true
		prog.SelfMastered = true
		prog.MasteryState = StateMastered
		prog.NextReviewAt = nil
		outcome.StonesAwarded = RewardSurpriseMasteryStones
		outcome.Message = "そくとう マスター かくてい👑 ちょうレア ボーナス！"
		e.markLatestCycleMastered(ctx, childID, in.SkillID, ev.answeredAt)
		return
	}
	if prog.MasteryState == StateCrownReady {
		nextRev := computeNextReviewAt(ev.answeredAt, nextReviewFn)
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
