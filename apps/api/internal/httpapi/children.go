package httpapi

import (
	"context"
	"errors"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/reward"
	"github.com/go-chi/chi/v5"
)

const ctxActiveChildKey ctxKey = "family_active_child"

func activeChildFromCtx(ctx context.Context) family.ChildProfile {
	child, _ := ctx.Value(ctxActiveChildKey).(family.ChildProfile)
	return child
}

func sessionFromCtx(ctx context.Context) family.Session {
	sess, _ := ctx.Value(ctxSessionKey).(family.Session)
	return sess
}

func tokenFromCtx(ctx context.Context) string {
	token, _ := ctx.Value(ctxTokenKey).(string)
	return token
}

func (s *Server) unauthenticatedSessionView() family.AuthSessionView {
	return family.AuthSessionView{
		Authenticated:   false,
		ParentUnlocked:  false,
		Timezone:        family.DefaultTimezone,
		DayRolloverHour: family.DefaultDayRolloverHour,
		Children:        []family.ChildProfile{},
		DevMode:         s.deps.Auth.DevMode(),
	}
}

func (s *Server) learningDay(acc family.Account) string {
	return family.LearningDayOrDefault(s.deps.Clock.Now(), acc.EffectiveTimezone(), acc.EffectiveDayRolloverHour())
}

func (s *Server) learningDayFunc(acc family.Account) func(time.Time) string {
	tz := acc.EffectiveTimezone()
	rollover := acc.EffectiveDayRolloverHour()
	return func(t time.Time) string {
		return family.LearningDayOrDefault(t, tz, rollover)
	}
}

func (s *Server) nextLearningDayStartFunc(acc family.Account) func(time.Time) time.Time {
	tz := acc.EffectiveTimezone()
	rollover := acc.EffectiveDayRolloverHour()
	return func(t time.Time) time.Time {
		return family.NextLearningDayStartOrDefault(t, tz, rollover)
	}
}

func (s *Server) handleListChildren(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	activeChild := activeChildFromCtx(r.Context())
	children, err := s.deps.Auth.ListChildren(r.Context(), acc)
	if err != nil {
		writeInternalError(w, "list children", err)
		return
	}
	if children == nil {
		children = []family.ChildProfile{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"children":        children,
		"active_child_id": activeChild.ID,
	})
}

func (s *Server) handleCreateChild(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	var body struct {
		Name    string `json:"name"`
		ThemeID string `json:"theme_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	created, err := s.deps.Auth.CreateChild(r.Context(), acc, body.Name, body.ThemeID)
	if err != nil {
		if errors.Is(err, family.ErrInvalidChildName) || errors.Is(err, family.ErrInvalidTheme) || errors.Is(err, family.ErrMaxChildrenReached) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeInternalError(w, "create child", err)
		return
	}
	if _, profErr := s.deps.Reward.UpdateProfileForDay(r.Context(), created.ID, reward.ProfileUpdate{
		ThemeID: created.ThemeID,
	}, s.learningDay(acc)); profErr != nil {
		log.Printf("sync initial theme for child %s: %v", created.ID, profErr)
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateChild(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	childID := chi.URLParam(r, "childId")
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	updated, err := s.deps.Auth.UpdateChildName(r.Context(), acc, childID, body.Name)
	if err != nil {
		if errors.Is(err, family.ErrInvalidChildName) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		if errors.Is(err, family.ErrChildNotFound) {
			writeError(w, http.StatusNotFound, "指定された子どもプロフィールが見つかりません")
			return
		}
		writeInternalError(w, "update child", err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleSwitchActiveChild(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	sess := sessionFromCtx(r.Context())
	token := tokenFromCtx(r.Context())
	var body struct {
		ChildID string `json:"child_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	if strings.TrimSpace(body.ChildID) == "" {
		writeError(w, http.StatusBadRequest, "child_id is required")
		return
	}
	target, err := s.deps.Auth.SwitchActiveChild(r.Context(), token, acc, body.ChildID)
	if err != nil {
		if errors.Is(err, family.ErrChildNotFound) {
			writeError(w, http.StatusForbidden, err.Error())
			return
		}
		writeInternalError(w, "switch active child", err)
		return
	}
	sess.ActiveChildID = target.ID
	view, err := s.deps.Auth.BuildSessionView(r.Context(), sess, acc)
	if err != nil {
		writeInternalError(w, "build session view", err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}
