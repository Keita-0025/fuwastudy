package httpapi

import (
	"crypto/subtle"
	"errors"
	"net/http"
	"strings"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
)

func (s *Server) handleUpdateLineReportSettings(w http.ResponseWriter, r *http.Request) {
	acc := accountFromCtx(r.Context())
	var body struct {
		Frequency string `json:"frequency"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, "invalid request body")
		return
	}
	saved, err := s.deps.FamilyReport.UpdateLineReportFrequency(r.Context(), acc.ID, body.Frequency)
	if err != nil {
		if errors.Is(err, family.ErrInvalidLineReportFrequency) {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		writeInternalError(w, "update line report settings", err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{
		"frequency": saved,
	})
}

func (s *Server) handleDailyLineReportJob(w http.ResponseWriter, r *http.Request) {
	if msg, ok := s.authorizeInternalJob(r); !ok {
		writeError(w, http.StatusForbidden, msg)
		return
	}
	res, err := s.deps.FamilyReport.RunDailyJob(r.Context())
	if err != nil {
		writeInternalError(w, "daily line job", err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) authorizeInternalJob(r *http.Request) (string, bool) {
	oidcHalfConfigured := (s.deps.Config.CloudSchedulerAudience != "") != (s.deps.Config.CloudSchedulerServiceAccount != "")
	if oidcHalfConfigured {
		return "oidc verifier is misconfigured", false
	}
	oidcEnabled := s.deps.OIDCVerifier != nil
	secret := s.deps.Config.InternalJobSecret
	secretEnabled := secret != ""

	if token, hasBearer := extractBearerToken(r.Header.Get("Authorization")); hasBearer && oidcEnabled {
		if err := s.deps.OIDCVerifier.Verify(r.Context(), token); err != nil {
			return "invalid oidc token", false
		}
		return "", true
	}

	if provided := r.Header.Get("X-Internal-Job-Secret"); provided != "" {
		if !secretEnabled {
			return "job secret auth is not configured", false
		}
		if subtle.ConstantTimeCompare([]byte(provided), []byte(secret)) != 1 {
			return "invalid job secret", false
		}
		return "", true
	}

	if !oidcEnabled && !secretEnabled && s.deps.Config.DevMode {
		return "", true
	}
	if !oidcEnabled && !secretEnabled {
		return "OIDC or INTERNAL_JOB_SECRET is required outside dev mode", false
	}
	return "missing job authentication", false
}

func extractBearerToken(authHeader string) (string, bool) {
	trimmed := strings.TrimSpace(authHeader)
	if len(trimmed) < len("Bearer ") {
		return "", false
	}
	if !strings.EqualFold(trimmed[:len("Bearer ")], "Bearer ") {
		return "", false
	}
	token := strings.TrimSpace(trimmed[len("Bearer "):])
	return token, true
}
