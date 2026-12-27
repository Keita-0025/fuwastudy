package httpapi

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/analytics"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/character"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/reward"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

var pngMagicHeader = []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1a, '\n'}

type Dependencies struct {
	Config       platform.Config
	Clock        platform.Clock
	DBMode       string
	Storage      platform.Storage
	Notifier     platform.Notifier
	Curriculum   *curriculum.Repository
	PDCA         *pdca.Engine
	Analytics    *analytics.Service
	Reward       *reward.Service
	Auth         *family.AuthService
	FamilyReport *family.ReportService
}

type Server struct {
	deps   Dependencies
	router http.Handler
}

type ctxKey string

const (
	ctxAccountKey ctxKey = "family_account"
	ctxSessionKey ctxKey = "family_session"
	ctxTokenKey   ctxKey = "family_token"
)

func NewServer(deps Dependencies) *Server {
	s := &Server{deps: deps}
	s.router = s.buildRouter()
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.router.ServeHTTP(w, r)
}

func (s *Server) buildRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)
	r.Use(middleware.Timeout(30 * time.Second))

	r.Get("/healthz", s.handleHealthz)
	r.Get("/content/audio/*", s.handleGetAudio)
	r.Get("/api/v1/characters", s.handleGetCharacters)

	r.Get("/api/v1/auth/session", s.handleGetSession)
	r.Post("/api/v1/auth/login", s.handleLogin)
	r.Post("/api/v1/auth/logout", s.handleLogout)

	r.Group(func(authed chi.Router) {
		authed.Use(s.requireFamilySession)
		authed.Get("/api/v1/assets/*", s.handleGetAsset)
		authed.Post("/api/v1/auth/parent-pin/verify", s.handleVerifyParentPIN)
		authed.Post("/api/v1/auth/parent-pin/lock", s.handleLockParentPIN)
		authed.Get("/api/v1/curriculum/tree", s.handleCurriculumTree)
		authed.Post("/api/v1/pdca/sessions", s.handleStartSession)
		authed.Post("/api/v1/pdca/attempts/batch", s.handleAttemptBatch)
		authed.Post("/api/v1/pdca/handwriting/evaluate", s.handleEvaluateHandwriting)

		authed.Get("/api/v1/rewards/state", s.handleRewardState)
		authed.Post("/api/v1/rewards/login-bonus", s.handleLoginBonus)
		authed.Post("/api/v1/rewards/gacha/pull", s.handleGachaPull)
		authed.Post("/api/v1/rewards/gacha/exchange", s.handleGachaExchange)
		authed.Put("/api/v1/rewards/profile", s.handleUpdateRewardProfile)
		authed.Put("/api/v1/rewards/stickers", s.handleSaveStickers)
		authed.Post("/api/v1/rewards/letters/{letterId}/read", s.handleMarkLetterRead)

		authed.Group(func(parent chi.Router) {
			parent.Use(s.requireParentUnlocked)
			parent.Get("/api/v1/parent/children", s.handleListChildren)
			parent.Post("/api/v1/parent/children", s.handleCreateChild)
			parent.Post("/api/v1/auth/active-child", s.handleSwitchActiveChild)
			parent.Get("/api/v1/parent/analytics", s.handleParentAnalytics)
			parent.Put("/api/v1/parent/rewards/tickets", s.handleSaveRealTickets)
			parent.Get("/api/v1/parent/line-report/preview", s.handleLineReportPreview)
			parent.Post("/api/v1/parent/line-report/send-test", s.handleLineReportSendTest)
		})
	})

	r.Post("/internal/jobs/daily-line-report", s.handleDailyLineReportJob)

	if s.deps.Config.WebDistDir != "" {
		if info, err := os.Stat(s.deps.Config.WebDistDir); err == nil && info.IsDir() {
			r.NotFound(s.handleSPAFallback)
		}
	}
	return r
}

func (s *Server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"status":       "ok",
		"storage_mode": s.deps.Storage.Mode(),
		"db_mode":      s.deps.DBMode,
		"line_mode":    s.deps.Notifier.Mode(),
	})
}

func (s *Server) handleGetAsset(w http.ResponseWriter, r *http.Request) {
	child := activeChildFromCtx(r.Context())
	rawKey := chi.URLParam(r, "*")
	safeKey, err := platform.SanitizeStorageKey(rawKey)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid asset key")
		return
	}
	expectedPrefix := "handwriting/" + child.ID + "/"
	if !strings.HasPrefix(safeKey, expectedPrefix) || !strings.HasSuffix(safeKey, ".png") {
		writeError(w, http.StatusForbidden, "asset access denied")
		return
	}
	data, _, err := s.deps.Storage.Get(r.Context(), safeKey)
	if err != nil {
		writeError(w, http.StatusNotFound, "asset not found")
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	http.ServeContent(w, r, filepath.Base(safeKey), time.Time{}, bytes.NewReader(data))
}

func (s *Server) handleGetAudio(w http.ResponseWriter, r *http.Request) {
	safeKey, err := platform.SanitizeStorageKey(chi.URLParam(r, "*"))
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid audio path")
		return
	}
	ext := strings.ToLower(filepath.Ext(safeKey))
	if ext != ".wav" && ext != ".mp3" && ext != ".ogg" && ext != ".m4a" {
		writeError(w, http.StatusNotFound, "audio asset not found")
		return
	}
	audioRoot := filepath.Join(s.deps.Config.ContentDir, "audio")
	root, err := os.OpenRoot(audioRoot)
	if err != nil {
		writeError(w, http.StatusNotFound, "audio asset not found")
		return
	}
	defer func() { _ = root.Close() }()
	f, err := root.Open(filepath.FromSlash(safeKey))
	if err != nil {
		writeError(w, http.StatusNotFound, "audio asset not generated yet")
		return
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil || info.IsDir() {
		writeError(w, http.StatusNotFound, "audio asset not found")
		return
	}
	w.Header().Set("X-Content-Type-Options", "nosniff")
	http.ServeContent(w, r, info.Name(), info.ModTime(), f)
}

func (s *Server) handleGetCharacters(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, character.DefaultCatalog())
}

func (s *Server) handleGetSession(w http.ResponseWriter, r *http.Request) {
	rawToken := readSessionCookie(r)
	sess, acc, ok, err := s.deps.Auth.ResolveSession(r.Context(), rawToken)
	if err != nil {
		writeInternalError(w, "session lookup", err)
		return
	}
	if !ok && s.deps.Auth.DevMode() {
		if token, devAcc, devErr := s.deps.Auth.EnsureDevSession(r.Context()); devErr == nil {
			s.setSessionCookie(w, token)
			devSess, _, _, _ := s.deps.Auth.ResolveSession(r.Context(), token)
			view, viewErr := s.deps.Auth.BuildSessionView(r.Context(), devSess, devAcc)
			if viewErr != nil {
				writeInternalError(w, "build dev session view", viewErr)
				return
			}
			writeJSON(w, http.StatusOK, view)
			return
		}
	}
	if !ok {
		writeJSON(w, http.StatusOK, s.unauthenticatedSessionView())
		return
	}
	view, err := s.deps.Auth.BuildSessionView(r.Context(), sess, acc)
	if err != nil {
		writeInternalError(w, "build session view", err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	token, acc, err := s.deps.Auth.Login(r.Context(), body.Email, body.Password)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	s.setSessionCookie(w, token)
	sess, _, _, _ := s.deps.Auth.ResolveSession(r.Context(), token)
	view, err := s.deps.Auth.BuildSessionView(r.Context(), sess, acc)
	if err != nil {
		writeInternalError(w, "build login session view", err)
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	_ = s.deps.Auth.Logout(r.Context(), readSessionCookie(r))
	http.SetCookie(w, s.newSessionCookie("", -1))
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleVerifyParentPIN(w http.ResponseWriter, r *http.Request) {
	var body struct {
		PIN string `json:"pin"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	view, err := s.deps.Auth.VerifyParentPIN(r.Context(), tokenFromCtx(r.Context()), body.PIN)
	if err != nil {
		writeError(w, http.StatusUnauthorized, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, view)
}

func (s *Server) handleLockParentPIN(w http.ResponseWriter, r *http.Request) {
	if err := s.deps.Auth.LockParentSession(r.Context(), tokenFromCtx(r.Context())); err != nil {
		writeInternalError(w, "lock parent session", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) requireFamilySession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rawToken := readSessionCookie(r)
		sess, acc, ok, err := s.deps.Auth.ResolveSession(r.Context(), rawToken)
		if err != nil {
			writeInternalError(w, "session resolution", err)
			return
		}
		if !ok && s.deps.Auth.DevMode() {
			if token, devAcc, devErr := s.deps.Auth.EnsureDevSession(r.Context()); devErr == nil {
				s.setSessionCookie(w, token)
				rawToken = token
				acc = devAcc
				sess, _, ok, _ = s.deps.Auth.ResolveSession(r.Context(), rawToken)
			}
		}
		if !ok {
			writeError(w, http.StatusUnauthorized, "ログインが必要です")
			return
		}
		activeChild, _, err := s.deps.Auth.ResolveActiveChild(r.Context(), sess, acc)
		if err != nil {
			writeInternalError(w, "active child resolution", err)
			return
		}
		ctx := context.WithValue(r.Context(), ctxAccountKey, acc)
		ctx = context.WithValue(ctx, ctxSessionKey, sess)
		ctx = context.WithValue(ctx, ctxTokenKey, rawToken)
		ctx = context.WithValue(ctx, ctxActiveChildKey, activeChild)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func (s *Server) requireParentUnlocked(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, ok := r.Context().Value(ctxSessionKey).(family.Session)
		if !ok || !s.deps.Auth.IsParentUnlocked(sess) {
			writeError(w, http.StatusForbidden, "親PINの認証が必要です")
			return
		}
		next.ServeHTTP(w, r)
	})
}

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

	type unitResp struct {
		curriculum.UnitBlock
		CrownTestReady bool `json:"crown_test_ready"`
	}
	unitsOut := make([]unitResp, 0, len(s.deps.Curriculum.Units()))
	for _, u := range s.deps.Curriculum.Units() {
		cleared := 0
		for _, sid := range u.SkillIDs {
			if p, ok := progMap[sid]; ok && (p.PracticeCleared || p.SelfMastered) {
				cleared++
			}
		}
		unitsOut = append(unitsOut, unitResp{
			UnitBlock:      u,
			CrownTestReady: cleared >= min(3, len(u.SkillIDs)),
		})
	}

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

func (s *Server) handleAttemptBatch(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	var body struct {
		Attempts []pdca.AttemptInput `json:"attempts"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	outcomes, _, err := s.deps.PDCA.RecordBatchForDay(
		r.Context(),
		child.ID,
		body.Attempts,
		s.learningDayFunc(acc),
		s.nextLearningDayStartFunc(acc),
	)
	if err != nil {
		writeInternalError(w, "record attempt batch", err)
		return
	}
	rewardSummary, err := s.applyAttemptRewards(r.Context(), child.ID, s.learningDay(acc), outcomes)
	if err != nil {
		writeInternalError(w, "apply attempt rewards", err)
		return
	}
	unlockedIDs, _ := s.deps.Reward.UnlockedLetterIDs(r.Context(), child.ID)
	if unlockedIDs == nil {
		unlockedIDs = []string{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"outcomes":                     outcomes,
		"total_stones_awarded":         rewardSummary.TotalStonesAwarded,
		"practice_stones_capped":       rewardSummary.PracticeStonesCapped,
		"daily_practice_stones_earned": rewardSummary.DailyPracticeStonesEarned,
		"daily_practice_stones_limit":  rewardSummary.DailyPracticeStonesLimit,
		"milestone_awards":             rewardSummary.MilestoneAwards,
		"wallet_stones":                rewardSummary.WalletStones,
		"unlocked_letter_ids":          unlockedIDs,
	})
}

func (s *Server) handleEvaluateHandwriting(w http.ResponseWriter, r *http.Request) {
	child := activeChildFromCtx(r.Context())
	var body struct {
		SkillID      string                     `json:"skill_id"`
		TargetChar   string                     `json:"target_char"`
		GuideMode    string                     `json:"guide_mode"`
		Strokes      [][]curriculum.StrokePoint `json:"strokes"`
		ImageDataURL string                     `json:"image_data_url"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}

	targetChar := body.TargetChar
	expectedStrokes := 0
	for _, q := range s.deps.Curriculum.QuestionsBySkill(body.SkillID) {
		if q.Format == "handwriting" {
			if q.HandwritingChar != "" {
				targetChar = q.HandwritingChar
			}
			if q.ExpectedStrokes > 0 {
				expectedStrokes = q.ExpectedStrokes
			}
			break
		}
	}
	res := curriculum.EvaluateHandwriting(targetChar, expectedStrokes, body.Strokes)

	hwID := platform.CryptoRandom{}.NewID("hw")
	imageURL := ""
	if rawImg, ok := decodePNGDataURL(body.ImageDataURL); ok {
		key := "handwriting/" + child.ID + "/" + hwID + ".png"
		if savedURL, err := s.deps.Storage.Put(r.Context(), key, "image/png", rawImg); err == nil {
			imageURL = savedURL
		}
	}

	_ = s.deps.PDCA.SaveHandwriting(r.Context(), pdca.HandwritingRecord{
		ID:             hwID,
		ChildID:        child.ID,
		SkillID:        body.SkillID,
		TargetChar:     targetChar,
		GuideMode:      body.GuideMode,
		Score:          res.Score,
		Passed:         res.Passed,
		MirrorDetected: res.MirrorDetected,
		Strokes:        body.Strokes,
		ImageURL:       imageURL,
		CreatedAt:      s.deps.Clock.Now(),
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"handwriting_id":  hwID,
		"passed":          res.Passed,
		"score":           res.Score,
		"stroke_count_ok": res.StrokeCountOK,
		"direction_ok":    res.DirectionOK,
		"start_end_ok":    res.StartEndOK,
		"mirror_detected": res.MirrorDetected,
		"feedback":        res.Feedback,
		"image_url":       imageURL,
	})
}

func (s *Server) handleRewardState(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	st, err := s.deps.Reward.GetStateForDay(r.Context(), child.ID, s.learningDay(acc))
	if err != nil {
		writeInternalError(w, "get reward state", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleLoginBonus(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	res, err := s.deps.Reward.ClaimDailyLoginBonusForDay(r.Context(), child.ID, s.learningDay(acc))
	if err != nil {
		writeInternalError(w, "claim login bonus", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGachaPull(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	var body struct {
		UseTicket bool `json:"use_ticket"`
	}
	_ = decodeJSON(r, &body)
	res, err := s.deps.Reward.PullGachaForDay(r.Context(), child.ID, body.UseTicket, s.learningDay(acc))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleGachaExchange(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	var body struct {
		ItemID string `json:"item_id"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := s.deps.Reward.ExchangeShardItemForDay(r.Context(), child.ID, body.ItemID, s.learningDay(acc))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleUpdateRewardProfile(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	var body reward.ProfileUpdate
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := s.deps.Reward.UpdateProfileForDay(r.Context(), child.ID, body, s.learningDay(acc))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if body.ThemeID != "" {
		if syncErr := s.deps.Auth.UpdateChildTheme(r.Context(), acc.ID, child.ID, body.ThemeID); syncErr != nil {
			log.Printf("sync child theme %s: %v", child.ID, syncErr)
		}
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleSaveStickers(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	var body struct {
		Placements []reward.StickerPlacement `json:"placements"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	st, err := s.deps.Reward.SaveStickerPlacementsForDay(r.Context(), child.ID, body.Placements, s.learningDay(acc))
	if err != nil {
		writeInternalError(w, "save stickers", err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleMarkLetterRead(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	letterID := chi.URLParam(r, "letterId")
	st, err := s.deps.Reward.MarkLetterReadForDay(r.Context(), child.ID, letterID, s.learningDay(acc))
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, st)
}

func (s *Server) handleParentAnalytics(w http.ResponseWriter, r *http.Request) {
	child := activeChildFromCtx(r.Context())
	report, err := s.deps.Analytics.BuildDashboard(r.Context(), child.ID)
	if err != nil {
		writeInternalError(w, "build analytics", err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleSaveRealTickets(w http.ResponseWriter, r *http.Request) {
	child := activeChildFromCtx(r.Context())
	var body struct {
		Tickets []reward.RealRewardTicket `json:"tickets"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	saved, err := s.deps.Reward.SaveRealTickets(r.Context(), child.ID, body.Tickets)
	if err != nil {
		writeInternalError(w, "save tickets", err)
		return
	}
	writeJSON(w, http.StatusOK, saved)
}

func (s *Server) handleLineReportPreview(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	resp, err := s.deps.FamilyReport.GetPreviewAndHistoryForChild(r.Context(), acc, child)
	if err != nil {
		writeInternalError(w, "line report preview", err)
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) handleLineReportSendTest(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	child := activeChildFromCtx(r.Context())
	rec, err := s.deps.FamilyReport.SendDailyReportForChild(r.Context(), acc, child)
	if err != nil {
		log.Printf("line report send failed: %v", err)
		writeError(w, http.StatusBadGateway, "LINEレポートの送信に失敗しました")
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleDailyLineReportJob(w http.ResponseWriter, r *http.Request) {
	secret := s.deps.Config.InternalJobSecret
	if secret != "" {
		provided := r.Header.Get("X-Internal-Job-Secret")
		if subtle.ConstantTimeCompare([]byte(provided), []byte(secret)) != 1 {
			writeError(w, http.StatusForbidden, "invalid job secret")
			return
		}
	} else if !s.deps.Config.DevMode {
		writeError(w, http.StatusForbidden, "INTERNAL_JOB_SECRET is required outside dev mode")
		return
	}

	rec, err := s.deps.FamilyReport.RunDailyJob(r.Context())
	if err != nil {
		writeInternalError(w, "daily line job", err)
		return
	}
	writeJSON(w, http.StatusOK, rec)
}

func (s *Server) handleSPAFallback(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/internal/") {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	root, err := os.OpenRoot(s.deps.Config.WebDistDir)
	if err != nil {
		writeError(w, http.StatusNotFound, "not found")
		return
	}
	defer func() { _ = root.Close() }()

	cleanPath := strings.TrimPrefix(filepath.Clean("/"+r.URL.Path), "/")
	if cleanPath != "" && !strings.Contains(cleanPath, "..") {
		if f, err := root.Open(filepath.FromSlash(cleanPath)); err == nil {
			defer func() { _ = f.Close() }()
			if info, statErr := f.Stat(); statErr == nil && !info.IsDir() {
				http.ServeContent(w, r, info.Name(), info.ModTime(), f)
				return
			}
		}
	}
	idx, err := root.Open("index.html")
	if err != nil {
		writeError(w, http.StatusNotFound, "index not found")
		return
	}
	defer func() { _ = idx.Close() }()
	info, err := idx.Stat()
	if err != nil {
		writeError(w, http.StatusNotFound, "index not found")
		return
	}
	http.ServeContent(w, r, "index.html", info.ModTime(), idx)
}

func (s *Server) newSessionCookie(token string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     family.SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.deps.Config.CookieSecure,
		MaxAge:   maxAge,
	}
}

func (s *Server) setSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, s.newSessionCookie(token, 30*24*3600))
}

func readSessionCookie(r *http.Request) string {
	c, err := r.Cookie(family.SessionCookieName)
	if err != nil {
		return ""
	}
	return c.Value
}

func accountFromCtx(ctx context.Context) family.Account {
	acc, _ := ctx.Value(ctxAccountKey).(family.Account)
	return acc
}

func decodeJSON(r *http.Request, dst any) error {
	defer func() { _ = r.Body.Close() }()
	limited := io.LimitReader(r.Body, 4*1024*1024)
	dec := json.NewDecoder(limited)
	if err := dec.Decode(dst); err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeInternalError(w http.ResponseWriter, action string, err error) {
	log.Printf("internal error during %s: %v", action, err)
	writeError(w, http.StatusInternalServerError, "サーバー内部エラーが発生しました")
}

func decodePNGDataURL(dataURL string) ([]byte, bool) {
	const prefix = "data:image/png;base64,"
	if !strings.HasPrefix(dataURL, prefix) {
		return nil, false
	}
	raw, err := base64.StdEncoding.DecodeString(strings.TrimPrefix(dataURL, prefix))
	if err != nil || len(raw) < len(pngMagicHeader) || len(raw) > 2*1024*1024 {
		return nil, false
	}
	if !bytes.HasPrefix(raw, pngMagicHeader) {
		return nil, false
	}
	return raw, true
}
