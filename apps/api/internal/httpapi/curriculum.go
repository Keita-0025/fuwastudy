package httpapi

import (
	"net/http"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
)

func (s *Server) handleCurriculumTree(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	progMap, err := s.deps.PDCA.ProgressMap(r.Context(), child.ID)
	if err != nil {
		writeInternalError(w, "load progress", err)
		return
	}
	introGear, err := s.deps.PDCA.IsIntroGearActive(r.Context(), child.ID, child.StartedAt)
	if err != nil {
		writeInternalError(w, "compute intro gear", err)
		return
	}

	now := s.deps.Clock.Now()
	dayFn := s.learningDayFunc(acc)
	type skillNodeResp struct {
		curriculum.Skill
		MasteryState         pdca.MasteryState `json:"mastery_state"`
		PracticeCleared      bool              `json:"practice_cleared"`
		SelfMastered         bool              `json:"self_mastered"`
		DueForDelayedMastery bool              `json:"due_for_delayed_mastery"`
	}
	skillsOut := make([]skillNodeResp, 0, len(s.deps.Curriculum.Skills()))
	for _, sk := range s.deps.Curriculum.Skills() {
		p, ok := progMap[sk.ID]
		state := pdca.StateNew
		due := false
		if ok {
			state = p.MasteryState
			due = pdca.IsDueForSurpriseMastery(p, now, dayFn)
		}
		skillsOut = append(skillsOut, skillNodeResp{
			Skill:                sk,
			MasteryState:         state,
			PracticeCleared:      p.PracticeCleared,
			SelfMastered:         p.SelfMastered,
			DueForDelayedMastery: due,
		})
	}

	unitsOut := pdca.EvaluateUnitStages(s.deps.Curriculum.Units(), progMap)

	writeJSON(w, http.StatusOK, map[string]any{
		"subjects":          s.deps.Curriculum.Subjects(),
		"units":             unitsOut,
		"skills":            skillsOut,
		"intro_gear_active": introGear,
	})
}

func (s *Server) handleStartSession(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	var body struct {
		SubjectID string           `json:"subject_id"`
		UnitID    string           `json:"unit_id"`
		Mode      pdca.SessionMode `json:"mode"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	sess, err := s.deps.PDCA.StartSessionForDay(r.Context(), child.ID, child.StartedAt, body.SubjectID, body.UnitID, body.Mode, s.learningDayFunc(acc))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, sess)
}
