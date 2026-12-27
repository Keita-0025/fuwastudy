package pdca

import (
	"fmt"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

type recentAttemptHistory struct {
	lastIDOrderBySkill  map[string]map[string]int
	lastKeyOrderBySkill map[string]map[string]int
}

func questionContentKey(q curriculum.Question) string {
	if q.Format == "clock_read" {
		return fmt.Sprintf("clock:%d:%d", q.ClockHour, q.ClockMinute)
	}
	if q.VisualEmoji != "" {
		return q.Prompt + "|" + q.VisualEmoji
	}
	return q.Prompt
}

func buildRecentAttemptHistory(repo *curriculum.Repository, attempts []AttemptRecord) recentAttemptHistory {
	h := recentAttemptHistory{
		lastIDOrderBySkill:  make(map[string]map[string]int),
		lastKeyOrderBySkill: make(map[string]map[string]int),
	}
	order := 0
	for _, a := range attempts {
		if a.IgnoredRapidTap || a.SkillID == "" || a.QuestionID == "" {
			continue
		}
		order++
		if h.lastIDOrderBySkill[a.SkillID] == nil {
			h.lastIDOrderBySkill[a.SkillID] = make(map[string]int)
			h.lastKeyOrderBySkill[a.SkillID] = make(map[string]int)
		}
		h.lastIDOrderBySkill[a.SkillID][a.QuestionID] = order
		if q, ok := repo.ResolveQuestion(a.QuestionID); ok {
			if key := questionContentKey(q); key != "" {
				h.lastKeyOrderBySkill[a.SkillID][key] = order
			}
		}
	}
	return h
}

func (e *Engine) selectDynamicQuestion(
	skillID string,
	mode SessionMode,
	preferHandwriting bool,
	hist recentAttemptHistory,
	sessionUsedIDs map[string]bool,
	sessionUsedKeys map[string]bool,
) curriculum.Question {
	candidates := e.repo.DynamicCandidates(skillID)
	if len(candidates) == 0 {
		q := e.pickQuestionForSkill(skillID, preferHandwriting, false)
		return e.finalizeTestQuestion(q, mode)
	}

	preferred := filterByHandwritingPreference(candidates, preferHandwriting)
	pool := selectFreshestCandidates(preferred, skillID, hist, sessionUsedIDs, sessionUsedKeys)
	if len(pool) == 0 {
		pool = selectFreshestCandidates(candidates, skillID, hist, sessionUsedIDs, sessionUsedKeys)
	}
	if len(pool) == 0 {
		pool = candidates
	}

	picked := pool[e.rng.Intn(len(pool))]
	sessionUsedIDs[picked.ID] = true
	if key := questionContentKey(picked); key != "" {
		sessionUsedKeys[key] = true
	}
	return e.finalizeTestQuestion(picked, mode)
}

func filterByHandwritingPreference(candidates []curriculum.Question, preferHandwriting bool) []curriculum.Question {
	var out []curriculum.Question
	for _, q := range candidates {
		isHW := q.Format == "handwriting"
		if preferHandwriting == isHW {
			out = append(out, q)
		}
	}
	if len(out) == 0 {
		return candidates
	}
	return out
}

func selectFreshestCandidates(
	candidates []curriculum.Question,
	skillID string,
	hist recentAttemptHistory,
	sessionUsedIDs map[string]bool,
	sessionUsedKeys map[string]bool,
) []curriculum.Question {
	idOrder := hist.lastIDOrderBySkill[skillID]
	keyOrder := hist.lastKeyOrderBySkill[skillID]

	var unusedInSession []curriculum.Question
	for _, q := range candidates {
		key := questionContentKey(q)
		if !sessionUsedIDs[q.ID] && (key == "" || !sessionUsedKeys[key]) {
			unusedInSession = append(unusedInSession, q)
		}
	}
	if len(unusedInSession) == 0 {
		return nil
	}

	var unseenBoth, unseenID []curriculum.Question
	for _, q := range unusedInSession {
		key := questionContentKey(q)
		seenID := idOrder[q.ID] > 0
		seenKey := key != "" && keyOrder[key] > 0
		if !seenID && !seenKey {
			unseenBoth = append(unseenBoth, q)
		} else if !seenID {
			unseenID = append(unseenID, q)
		}
	}
	if len(unseenBoth) > 0 {
		return unseenBoth
	}
	if len(unseenID) > 0 {
		return unseenID
	}

	minRecency := -1
	var oldest []curriculum.Question
	for _, q := range unusedInSession {
		recency := max(idOrder[q.ID], keyOrder[questionContentKey(q)])
		if minRecency == -1 || recency < minRecency {
			minRecency = recency
			oldest = []curriculum.Question{q}
		} else if recency == minRecency {
			oldest = append(oldest, q)
		}
	}
	return oldest
}

func (e *Engine) finalizeTestQuestion(q curriculum.Question, mode SessionMode) curriculum.Question {
	q = curriculum.NormalizeQuestion(q)
	q.Role = string(mode)
	if q.Format == "handwriting" {
		q.HandwritingGuide = "blank"
	} else if len(q.Options) > 1 {
		q.Options = e.shuffleOptions(q.Options)
	}
	return q
}

func (e *Engine) buildPracticeSetForUnit(
	subjectSkills []curriculum.Skill,
	unitID string,
	progMap map[string]SkillProgress,
	introGear bool,
) []curriculum.Question {
	unlockedSkills := e.unlockedSkillsForSubject(subjectSkills, progMap)
	if len(unlockedSkills) == 0 {
		unlockedSkills = subjectSkills
	}

	primaryPool := unlockedSkills
	if unitID != "" {
		if unitSkills := e.skillsForUnit(unitID); len(unitSkills) > 0 {
			primaryPool = unitSkills
		}
	}

	knownInPrimary, stretchInPrimary := splitKnownAndStretch(primaryPool, progMap)
	knownUnlocked, _ := splitKnownAndStretch(unlockedSkills, progMap)

	knownPool := mergeUniqueSkills(knownInPrimary, knownUnlocked)
	if len(knownPool) == 0 {
		return e.buildDayOnePracticeSet(primaryPool, stretchInPrimary, introGear)
	}

	newSkill := primaryPool[len(primaryPool)-1]
	if len(stretchInPrimary) > 0 {
		newSkill = stretchInPrimary[0]
	}

	set := make([]curriculum.Question, 0, 10)
	usedIDs := make(map[string]bool)
	encounterQ := e.buildPracticeEncounter(newSkill.ID, introGear)
	usedIDs[encounterQ.ID] = true
	set = append(set, encounterQ)

	if len(knownPool) >= 2 {
		for i := 0; i < 2; i++ {
			q := e.pickPracticeVariant(knownPool[i].ID, introGear, usedIDs)
			q.Role = "delayed_spacer"
			set = append(set, q)
		}
	} else {
		q1 := e.pickPracticeVariant(knownPool[0].ID, introGear, usedIDs)
		q1.Role = "delayed_spacer"
		set = append(set, q1)

		q2 := e.pickPracticeVariant(knownPool[0].ID, introGear, usedIDs)
		q2.Role = "delayed_spacer"
		set = append(set, q2)
	}

	recallQ := e.buildPracticeRecallVariant(newSkill.ID, encounterQ.Format == "handwriting", introGear, usedIDs)
	set = append(set, recallQ)

	for len(set) < 10 {
		idx := (len(set) - 2) % len(knownPool)
		q := e.pickPracticeVariant(knownPool[idx].ID, introGear, usedIDs)
		q.Role = "known_easy"
		if q.Format == "handwriting" && !introGear {
			q.HandwritingGuide = "faint"
		}
		set = append(set, q)
	}
	return set
}

func (e *Engine) buildDayOnePracticeSet(
	primaryPool []curriculum.Skill,
	stretchInPrimary []curriculum.Skill,
	introGear bool,
) []curriculum.Question {
	source := stretchInPrimary
	if len(source) == 0 {
		source = primaryPool
	}
	if len(source) == 0 {
		return nil
	}

	primary := source[0]
	hasCompanion := len(source) >= 2
	var companion curriculum.Skill
	if hasCompanion {
		companion = source[1]
	}

	set := make([]curriculum.Question, 0, 6)
	usedIDs := make(map[string]bool)
	encounterQ := e.buildPracticeEncounter(primary.ID, introGear)
	usedIDs[encounterQ.ID] = true
	set = append(set, encounterQ)

	if hasCompanion {
		spacer1 := e.pickPracticeVariant(companion.ID, introGear, usedIDs)
		spacer1.Role = "delayed_spacer"
		set = append(set, spacer1)
	}

	if encounterQ.Format == "handwriting" {
		spacer2 := e.pickQuestionForSkill(primary.ID, false, introGear)
		spacer2.Role = "delayed_spacer"
		usedIDs[spacer2.ID] = true
		set = append(set, spacer2)
	} else {
		spacerSkill := primary.ID
		if hasCompanion {
			spacerSkill = companion.ID
		}
		spacer2 := e.pickPracticeVariant(spacerSkill, introGear, usedIDs)
		spacer2.Role = "delayed_spacer"
		set = append(set, spacer2)
	}

	recallQ := e.buildPracticeRecallVariant(primary.ID, encounterQ.Format == "handwriting", introGear, usedIDs)
	set = append(set, recallQ)

	if hasCompanion {
		easy1 := e.pickPracticeVariant(companion.ID, introGear, usedIDs)
		easy1.Role = "known_easy"
		set = append(set, easy1)
	}

	easy2 := e.pickPracticeVariant(primary.ID, introGear, usedIDs)
	easy2.Role = "known_easy"
	set = append(set, easy2)
	return set
}

func (e *Engine) pickPracticeVariant(skillID string, introGear bool, usedIDs map[string]bool) curriculum.Question {
	base := e.pickQuestionForSkill(skillID, false, introGear)
	if base.ID != "" && !usedIDs[base.ID] {
		usedIDs[base.ID] = true
		return base
	}
	for _, cand := range e.repo.DynamicCandidates(skillID) {
		if cand.Format == "handwriting" || usedIDs[cand.ID] {
			continue
		}
		usedIDs[cand.ID] = true
		return curriculum.NormalizeQuestion(cand)
	}
	return base
}

func (e *Engine) buildPracticeRecallVariant(skillID string, preferHandwriting, introGear bool, usedIDs map[string]bool) curriculum.Question {
	if preferHandwriting {
		q := e.buildPracticeRecall(skillID, true, introGear)
		usedIDs[q.ID] = true
		return q
	}
	q := e.pickPracticeVariant(skillID, introGear, usedIDs)
	q.Role = "delayed_recall"
	return q
}

func (e *Engine) unlockedSkillsForSubject(subjectSkills []curriculum.Skill, progMap map[string]SkillProgress) []curriculum.Skill {
	unlockedUnits := make(map[string]bool)
	for _, st := range EvaluateUnitStages(e.repo.Units(), progMap) {
		if st.Unlocked {
			unlockedUnits[st.ID] = true
		}
	}
	out := make([]curriculum.Skill, 0, len(subjectSkills))
	for _, sk := range subjectSkills {
		if unlockedUnits[sk.UnitID] {
			out = append(out, sk)
		}
	}
	return out
}

func (e *Engine) skillsForUnit(unitID string) []curriculum.Skill {
	u, ok := e.repo.Unit(unitID)
	if !ok {
		return nil
	}
	out := make([]curriculum.Skill, 0, len(u.SkillIDs))
	for _, sid := range u.SkillIDs {
		if sk, ok := e.repo.Skill(sid); ok {
			out = append(out, sk)
		}
	}
	return out
}

func splitKnownAndStretch(skills []curriculum.Skill, progMap map[string]SkillProgress) ([]curriculum.Skill, []curriculum.Skill) {
	var known []curriculum.Skill
	var stretch []curriculum.Skill
	for _, sk := range skills {
		p, ok := progMap[sk.ID]
		if ok && (p.PracticeCleared || p.SelfMastered) && p.MasteryState != StateRevengeNeeded {
			known = append(known, sk)
		} else {
			stretch = append(stretch, sk)
		}
	}
	return known, stretch
}

func mergeUniqueSkills(first, second []curriculum.Skill) []curriculum.Skill {
	seen := make(map[string]bool, len(first)+len(second))
	out := make([]curriculum.Skill, 0, len(first)+len(second))
	for _, sk := range first {
		if !seen[sk.ID] {
			seen[sk.ID] = true
			out = append(out, sk)
		}
	}
	for _, sk := range second {
		if !seen[sk.ID] {
			seen[sk.ID] = true
			out = append(out, sk)
		}
	}
	return out
}
