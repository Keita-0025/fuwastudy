package pdca

import (
	"sort"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

type StageStatus string

const (
	StageLocked    StageStatus = "locked"
	StageActive    StageStatus = "active"
	StageBossReady StageStatus = "boss_ready"
	StageCleared   StageStatus = "cleared"
	StageMastered  StageStatus = "mastered"
)

type UnitStageProgress struct {
	curriculum.UnitBlock
	CrownTestReady bool        `json:"crown_test_ready"`
	Unlocked       bool        `json:"unlocked"`
	BossCleared    bool        `json:"boss_cleared"`
	ClearedCount   int         `json:"cleared_count"`
	MasteredCount  int         `json:"mastered_count"`
	TotalCount     int         `json:"total_count"`
	StageStatus    StageStatus `json:"stage_status"`
}

func EvaluateUnitStages(units []curriculum.UnitBlock, progMap map[string]SkillProgress) []UnitStageProgress {
	bySubject := make(map[string][]curriculum.UnitBlock)
	for _, u := range units {
		bySubject[u.SubjectID] = append(bySubject[u.SubjectID], u)
	}

	stageByID := make(map[string]UnitStageProgress, len(units))
	for _, subUnits := range bySubject {
		sorted := append([]curriculum.UnitBlock(nil), subUnits...)
		sort.SliceStable(sorted, func(i, j int) bool {
			return sorted[i].Order < sorted[j].Order
		})

		prevUnlocked := true
		prevBossCleared := true
		for idx, u := range sorted {
			cleared, crownOrMastered, mastered := countUnitSkills(u.SkillIDs, progMap)
			total := len(u.SkillIDs)
			bossCleared := total > 0 && crownOrMastered == total
			crownReady := total > 0 && cleared >= min(3, total)
			unlocked := idx == 0 || u.Order <= 1 || (prevUnlocked && prevBossCleared)
			status := computeStageStatus(unlocked, bossCleared, crownReady, mastered, total)

			stageByID[u.ID] = UnitStageProgress{
				UnitBlock:      u,
				CrownTestReady: crownReady,
				Unlocked:       unlocked,
				BossCleared:    bossCleared,
				ClearedCount:   cleared,
				MasteredCount:  mastered,
				TotalCount:     total,
				StageStatus:    status,
			}
			prevUnlocked = unlocked
			prevBossCleared = bossCleared
		}
	}

	out := make([]UnitStageProgress, 0, len(units))
	for _, u := range units {
		out = append(out, stageByID[u.ID])
	}
	return out
}

func FindUnitStage(units []curriculum.UnitBlock, progMap map[string]SkillProgress, unitID string) (UnitStageProgress, bool) {
	for _, st := range EvaluateUnitStages(units, progMap) {
		if st.ID == unitID {
			return st, true
		}
	}
	return UnitStageProgress{}, false
}

func countUnitSkills(skillIDs []string, progMap map[string]SkillProgress) (int, int, int) {
	cleared := 0
	crownOrMastered := 0
	mastered := 0
	for _, sid := range skillIDs {
		p, ok := progMap[sid]
		if !ok {
			continue
		}
		if p.PracticeCleared || p.SelfMastered {
			cleared++
		}
		if p.MasteryState == StateCrownReady || p.MasteryState == StateMastered || p.SelfMastered {
			crownOrMastered++
		}
		if p.MasteryState == StateMastered || p.SelfMastered {
			mastered++
		}
	}
	return cleared, crownOrMastered, mastered
}

func computeStageStatus(unlocked, bossCleared, crownReady bool, mastered, total int) StageStatus {
	switch {
	case !unlocked:
		return StageLocked
	case total > 0 && mastered == total:
		return StageMastered
	case bossCleared:
		return StageCleared
	case crownReady:
		return StageBossReady
	default:
		return StageActive
	}
}
