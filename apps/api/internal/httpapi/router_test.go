package httpapi_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/analytics"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/httpapi"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/reward"
)

type testEnv struct {
	srv       *httpapi.Server
	clk       *platform.FixedClock
	famStore  *family.MemoryStore
	jobSecret string
}

func newTestEnv(t *testing.T, start time.Time) *testEnv {
	t.Helper()
	repo, err := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	if err != nil {
		t.Fatalf("load content: %v", err)
	}
	clk := &platform.FixedClock{Current: start}
	rng := platform.CryptoRandom{}
	cfg := platform.Config{
		StorageMode:       "local",
		LocalStorageDir:   t.TempDir(),
		PublicBaseURL:     "http://localhost:8080",
		InternalJobSecret: "job-secret-for-unit-test",
		DevMode:           false,
	}
	storage, err := platform.NewStorage(cfg, clk)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	pdcaStore := pdca.NewMemoryStore()
	pdcaEngine := pdca.NewEngine(repo, pdcaStore, clk, rng)
	analyticsSvc := analytics.NewService(repo, pdcaEngine)
	rewardSvc := reward.NewService(repo, reward.NewMemoryStore(), pdcaEngine, clk, rng)
	famStore := family.NewMemoryStore()
	authSvc := family.NewAuthService(famStore, clk, rng, false)
	_, err = authSvc.BootstrapAccount(context.Background(), "mom@example.com", "pw-unit-test", "7391", "ひまり")
	if err != nil {
		t.Fatalf("bootstrap: %v", err)
	}
	notifier := &platform.StubNotifier{}
	reportSvc := family.NewReportService(famStore, analyticsSvc, notifier, storage, clk, rng, cfg.PublicBaseURL)

	srv := httpapi.NewServer(httpapi.Dependencies{
		Config:       cfg,
		Clock:        clk,
		DBMode:       "memory",
		Storage:      storage,
		Notifier:     notifier,
		Curriculum:   repo,
		PDCA:         pdcaEngine,
		Analytics:    analyticsSvc,
		Reward:       rewardSvc,
		Auth:         authSvc,
		FamilyReport: reportSvc,
	})
	return &testEnv{srv: srv, clk: clk, famStore: famStore, jobSecret: cfg.InternalJobSecret}
}

func newTestServer(t *testing.T) (*httpapi.Server, string) {
	t.Helper()
	env := newTestEnv(t, time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
	return env.srv, env.jobSecret
}

func loginAndUnlockParent(t *testing.T, srv *httpapi.Server) *http.Cookie {
	t.Helper()
	loginBody, _ := json.Marshal(map[string]string{"email": "mom@example.com", "password": "pw-unit-test"})
	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d", rec.Code)
	}
	cookie := rec.Result().Cookies()[0]

	pinBody, _ := json.Marshal(map[string]string{"pin": "7391"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/parent-pin/verify", bytes.NewReader(pinBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PIN verify failed: %d", rec.Code)
	}
	return cookie
}

func TestSecurityAuthPINLockoutAssetsAndSVGBan(t *testing.T) {
	srv, jobSecret := newTestServer(t)

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/assets/handwriting/child_primary/a.png", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on unauthenticated asset access, got %d", rec.Code)
	}

	loginBody, _ := json.Marshal(map[string]string{"email": "mom@example.com", "password": "pw-unit-test"})
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d", rec.Code)
	}
	cookie := rec.Result().Cookies()[0]

	svgDataURL := "data:image/svg+xml;base64," + base64.StdEncoding.EncodeToString([]byte("<svg><script>alert(1)</script></svg>"))
	hwBody, _ := json.Marshal(map[string]any{
		"skill_id":       "jp_hira_し",
		"target_char":    "し",
		"guide_mode":     "blank",
		"strokes":        [][][]float64{},
		"image_data_url": svgDataURL,
	})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pdca/handwriting/evaluate", bytes.NewReader(hwBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	var hwResp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &hwResp)
	if hwResp["image_url"] != "" {
		t.Fatalf("SVG data URL must be rejected, got image_url=%v", hwResp["image_url"])
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/assets/handwriting/other_child/test.png", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-child asset access, got %d", rec.Code)
	}

	pinBody, _ := json.Marshal(map[string]string{"pin": "7391"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/parent-pin/verify", bytes.NewReader(pinBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("PIN verify failed: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/parent/analytics", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("parent analytics failed: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/parent-pin/lock", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("parent lock failed: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/parent/analytics", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 after parent re-lock, got %d", rec.Code)
	}

	jobReq := httptest.NewRequest(http.MethodPost, "/internal/jobs/daily-line-report", nil)
	jobReq.Header.Set("X-Internal-Job-Secret", jobSecret)
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, jobReq)
	if rec.Code != http.StatusOK {
		t.Fatalf("internal job status = %d", rec.Code)
	}
}

func TestMultiChildIsolationAndCrossFamilySwitchRejection(t *testing.T) {
	env := newTestEnv(t, time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
	rng := platform.CryptoRandom{}
	pwHash, _ := family.HashSecret("other-pw", rng.Bytes)
	pinHash, _ := family.HashSecret("9999", rng.Bytes)
	_ = env.famStore.UpsertAccount(context.Background(), family.Account{
		ID:              "fam_other",
		Email:           "other@example.com",
		PasswordHash:    pwHash,
		ParentPINHash:   pinHash,
		ChildID:         "child_other_family",
		ChildName:       "ゆうと",
		Timezone:        "Asia/Tokyo",
		DayRolloverHour: 4,
		StartedAt:       env.clk.Now(),
	})
	_ = env.famStore.CreateChild(context.Background(), family.ChildProfile{
		ID:        "child_other_family",
		FamilyID:  "fam_other",
		Name:      "ゆうと",
		ThemeID:   "sky",
		StartedAt: env.clk.Now(),
		CreatedAt: env.clk.Now(),
	})

	loginOnlyBody, _ := json.Marshal(map[string]string{"email": "mom@example.com", "password": "pw-unit-test"})
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginOnlyBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d", rec.Code)
	}
	lockedCookie := rec.Result().Cookies()[0]
	for _, check := range []struct {
		method string
		path   string
		body   string
	}{
		{http.MethodGet, "/api/v1/parent/children", ""},
		{http.MethodPost, "/api/v1/parent/children", `{"name":"そうた","theme_id":"sky"}`},
		{http.MethodPost, "/api/v1/auth/active-child", `{"child_id":"child_primary"}`},
	} {
		req := httptest.NewRequest(check.method, check.path, bytes.NewBufferString(check.body))
		req.AddCookie(lockedCookie)
		rec = httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("%s %s without parent PIN = %d, want 403", check.method, check.path, rec.Code)
		}
	}

	cookie := loginAndUnlockParent(t, env.srv)

	createBody, _ := json.Marshal(map[string]string{"name": "そうた", "theme_id": "lavender"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/parent/children", bytes.NewReader(createBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create child status = %d body=%s", rec.Code, rec.Body.String())
	}
	var child2 family.ChildProfile
	if err := json.Unmarshal(rec.Body.Bytes(), &child2); err != nil {
		t.Fatalf("decode child2: %v", err)
	}
	if child2.ID == "" || child2.Name != "そうた" || child2.ThemeID != "lavender" {
		t.Fatalf("unexpected child2: %+v", child2)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/parent/children", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list children status = %d", rec.Code)
	}
	var listResp struct {
		Children      []family.ChildProfile `json:"children"`
		ActiveChildID string                `json:"active_child_id"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &listResp)
	if len(listResp.Children) != 2 || listResp.ActiveChildID != "child_primary" {
		t.Fatalf("unexpected children list: %+v", listResp)
	}

	batchBody, _ := json.Marshal(map[string]any{
		"attempts": []map[string]any{{
			"client_event_id": "ev_c1_1",
			"session_id":      "sess_c1",
			"question_id":     "q_jp_hira_あ_listen",
			"skill_id":        "jp_hira_あ",
			"subject_id":      "japanese",
			"mode":            "crown_test",
			"selected_id":     "opt_あ",
			"expected_id":     "opt_あ",
			"is_correct":      true,
			"response_ms":     1200,
			"answered_at":     env.clk.Now().Format(time.RFC3339),
		}},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/pdca/attempts/batch", bytes.NewReader(batchBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("attempt batch status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/rewards/login-bonus", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("login bonus status = %d", rec.Code)
	}

	switchBody, _ := json.Marshal(map[string]string{"child_id": child2.ID})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/active-child", bytes.NewReader(switchBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch child status = %d body=%s", rec.Code, rec.Body.String())
	}
	var sessView family.AuthSessionView
	_ = json.Unmarshal(rec.Body.Bytes(), &sessView)
	if sessView.ActiveChildID != child2.ID || sessView.ChildID != child2.ID || sessView.ChildName != "そうた" || sessView.Timezone != "Asia/Tokyo" || sessView.DayRolloverHour != 4 {
		t.Fatalf("unexpected session view after switch: %+v", sessView)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/assets/handwriting/child_primary/sample.png", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when accessing sibling handwriting asset, got %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/rewards/state", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var child2Reward reward.RewardState
	_ = json.Unmarshal(rec.Body.Bytes(), &child2Reward)
	if child2Reward.ThemeID != "lavender" || child2Reward.ClaimedToday || child2Reward.Stones != 60 {
		t.Fatalf("child2 reward state must be isolated from child1, got %+v", child2Reward)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/parent/analytics", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var child2Analytics analytics.DashboardReport
	_ = json.Unmarshal(rec.Body.Bytes(), &child2Analytics)
	if len(child2Analytics.SkillStats) != 0 {
		t.Fatalf("child2 analytics must be empty, got %d skill stats", len(child2Analytics.SkillStats))
	}

	crossBody, _ := json.Marshal(map[string]string{"child_id": "child_other_family"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/active-child", bytes.NewReader(crossBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for cross-family child switch, got %d", rec.Code)
	}

	switchBackBody, _ := json.Marshal(map[string]string{"child_id": "child_primary"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/active-child", bytes.NewReader(switchBackBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch back to child1 failed: %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/rewards/state", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var child1Reward reward.RewardState
	_ = json.Unmarshal(rec.Body.Bytes(), &child1Reward)
	if !child1Reward.ClaimedToday || child1Reward.Stones != 140 {
		t.Fatalf("child1 reward state must remain intact (claimed_today=true, stones=140), got %+v", child1Reward)
	}
}

func TestLearningDayRolloverIntegrationAcrossEndpoints(t *testing.T) {
	jst, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatalf("load jst: %v", err)
	}
	env := newTestEnv(t, time.Date(2026, 12, 10, 20, 0, 0, 0, jst))
	cookie := loginAndUnlockParent(t, env.srv)

	req := httptest.NewRequest(http.MethodPost, "/api/v1/rewards/login-bonus", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var bonus1 reward.LoginBonusResult
	_ = json.Unmarshal(rec.Body.Bytes(), &bonus1)
	if bonus1.AlreadyClaimed || bonus1.LoginStreak != 1 {
		t.Fatalf("initial login bonus unexpected: %+v", bonus1)
	}

	crownBody, _ := json.Marshal(map[string]any{
		"attempts": []map[string]any{{
			"client_event_id": "ev_crown_roll",
			"session_id":      "sess_crown",
			"question_id":     "q_jp_hira_あ_listen",
			"skill_id":        "jp_hira_あ",
			"subject_id":      "japanese",
			"mode":            "crown_test",
			"selected_id":     "opt_あ",
			"expected_id":     "opt_あ",
			"is_correct":      true,
			"response_ms":     1200,
			"answered_at":     env.clk.Now().Format(time.RFC3339),
		}},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/pdca/attempts/batch", bytes.NewReader(crownBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("crown attempt status = %d", rec.Code)
	}

	env.clk.Current = time.Date(2026, 12, 11, 3, 59, 59, 0, jst)

	pinBody, _ := json.Marshal(map[string]string{"pin": "7391"})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/parent-pin/verify", bytes.NewReader(pinBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("re-verify PIN status = %d", rec.Code)
	}

	req = httptest.NewRequest(http.MethodPost, "/api/v1/rewards/login-bonus", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var bonusBefore reward.LoginBonusResult
	_ = json.Unmarshal(rec.Body.Bytes(), &bonusBefore)
	if !bonusBefore.AlreadyClaimed {
		t.Fatalf("03:59:59 JST must still be same learning day: %+v", bonusBefore)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/parent/line-report/preview", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("LINE preview before 04:00 status = %d body=%s", rec.Code, rec.Body.String())
	}
	var lineBefore family.LineReportPreviewResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &lineBefore)
	if lineBefore.Preview.Date != "2026-12-10" {
		t.Fatalf("LINE report before 04:00 JST date = %q, want 2026-12-10", lineBefore.Preview.Date)
	}

	surpEarlyBody, _ := json.Marshal(map[string]any{
		"attempts": []map[string]any{{
			"client_event_id": "ev_surp_early",
			"session_id":      "sess_surp_1",
			"question_id":     "q_jp_hira_あ_listen",
			"skill_id":        "jp_hira_あ",
			"subject_id":      "japanese",
			"mode":            "surprise_mastery",
			"selected_id":     "opt_あ",
			"expected_id":     "opt_あ",
			"is_correct":      true,
			"response_ms":     1200,
			"answered_at":     env.clk.Now().Format(time.RFC3339),
		}},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/pdca/attempts/batch", bytes.NewReader(surpEarlyBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var surpEarlyResp struct {
		Outcomes []pdca.AttemptOutcome `json:"outcomes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &surpEarlyResp)
	if surpEarlyResp.Outcomes[0].MasteryState == pdca.StateMastered {
		t.Fatal("must not master before 04:00 JST rollover")
	}

	env.clk.Current = time.Date(2026, 12, 11, 4, 0, 0, 0, jst)

	req = httptest.NewRequest(http.MethodPost, "/api/v1/rewards/login-bonus", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var bonusAfter reward.LoginBonusResult
	_ = json.Unmarshal(rec.Body.Bytes(), &bonusAfter)
	if bonusAfter.AlreadyClaimed || bonusAfter.LoginStreak != 2 {
		t.Fatalf("04:00:00 JST must roll over to next day streak=2: %+v", bonusAfter)
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/parent/line-report/preview", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("LINE preview at 04:00 status = %d body=%s", rec.Code, rec.Body.String())
	}
	var lineAfter family.LineReportPreviewResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &lineAfter)
	if lineAfter.Preview.Date != "2026-12-11" {
		t.Fatalf("LINE report at 04:00 JST date = %q, want 2026-12-11", lineAfter.Preview.Date)
	}

	surpAfterBody, _ := json.Marshal(map[string]any{
		"attempts": []map[string]any{{
			"client_event_id": "ev_surp_after",
			"session_id":      "sess_surp_2",
			"question_id":     "q_jp_hira_あ_listen",
			"skill_id":        "jp_hira_あ",
			"subject_id":      "japanese",
			"mode":            "surprise_mastery",
			"selected_id":     "opt_あ",
			"expected_id":     "opt_あ",
			"is_correct":      true,
			"response_ms":     1200,
			"answered_at":     env.clk.Now().Format(time.RFC3339),
		}},
	})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/pdca/attempts/batch", bytes.NewReader(surpAfterBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	var surpAfterResp struct {
		Outcomes []pdca.AttemptOutcome `json:"outcomes"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &surpAfterResp)
	if surpAfterResp.Outcomes[0].MasteryState != pdca.StateMastered {
		t.Fatalf("expected StateMastered at 04:00 JST rollover, got %+v", surpAfterResp.Outcomes[0])
	}
}

func TestPracticeDailyStoneCapAnd4AMResetHTTP(t *testing.T) {
	jst, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatalf("load jst: %v", err)
	}
	env := newTestEnv(t, time.Date(2026, 12, 10, 21, 0, 0, 0, jst))
	cookie := loginAndUnlockParent(t, env.srv)

	sendAttempt := func(eventID, mode string, usedHint bool) (int, bool, int, int) {
		body, _ := json.Marshal(map[string]any{
			"attempts": []map[string]any{{
				"client_event_id": eventID,
				"session_id":      "sess_prac",
				"question_id":     "q_jp_hira_あ_listen",
				"skill_id":        "jp_hira_あ",
				"subject_id":      "japanese",
				"mode":            mode,
				"selected_id":     "opt_あ",
				"expected_id":     "opt_あ",
				"is_correct":      true,
				"response_ms":     1200,
				"used_hint":       usedHint,
				"answered_at":     env.clk.Now().Format(time.RFC3339),
			}},
		})
		req := httptest.NewRequest(http.MethodPost, "/api/v1/pdca/attempts/batch", bytes.NewReader(body))
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("attempt %s status = %d body=%s", eventID, rec.Code, rec.Body.String())
		}
		var resp struct {
			Outcomes                  []pdca.AttemptOutcome `json:"outcomes"`
			TotalStonesAwarded        int                   `json:"total_stones_awarded"`
			PracticeStonesCapped      bool                  `json:"practice_stones_capped"`
			DailyPracticeStonesEarned int                   `json:"daily_practice_stones_earned"`
			WalletStones              int                   `json:"wallet_stones"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &resp)
		if !resp.Outcomes[0].Accepted {
			t.Fatalf("attempt %s must still be accepted even when capped", eventID)
		}
		return resp.TotalStonesAwarded, resp.PracticeStonesCapped, resp.DailyPracticeStonesEarned, resp.WalletStones
	}

	for i := 1; i <= 3; i++ {
		awarded, capped, dailyEarned, _ := sendAttempt("ev_prac_day1_"+string(rune('0'+i)), "practice", false)
		if awarded != 5 || capped || dailyEarned != i*5 {
			t.Fatalf("day1 practice %d: awarded=%d capped=%v daily=%d, want 5/false/%d", i, awarded, capped, dailyEarned, i*5)
		}
	}

	awarded4, capped4, daily4, wallet4 := sendAttempt("ev_prac_day1_4", "practice", false)
	if awarded4 != 0 || !capped4 || daily4 != 15 || wallet4 != 75 {
		t.Fatalf("4th practice must be capped at 0 awarded (daily=15, wallet=75), got awarded=%d capped=%v daily=%d wallet=%d",
			awarded4, capped4, daily4, wallet4)
	}

	hintedCrownAwarded, hintedCrownCapped, _, walletAfterHinted := sendAttempt("ev_crown_hinted_capped", "crown_test", true)
	if hintedCrownAwarded != 0 || !hintedCrownCapped || walletAfterHinted != 75 {
		t.Fatalf("hinted crown_test must not bypass daily practice cap: awarded=%d capped=%v wallet=%d",
			hintedCrownAwarded, hintedCrownCapped, walletAfterHinted)
	}

	fallbackSurpriseAwarded, fallbackSurpriseCapped, _, walletAfterFallback := sendAttempt("ev_surprise_fallback_capped", "surprise_mastery", false)
	if fallbackSurpriseAwarded != 0 || !fallbackSurpriseCapped || walletAfterFallback != 75 {
		t.Fatalf("non-mastered surprise_mastery fallback must not bypass daily practice cap: awarded=%d capped=%v wallet=%d",
			fallbackSurpriseAwarded, fallbackSurpriseCapped, walletAfterFallback)
	}

	env.clk.Current = time.Date(2026, 12, 11, 3, 59, 59, 0, jst)
	awardedBeforeRoll, cappedBeforeRoll, _, _ := sendAttempt("ev_prac_before_4am", "practice", false)
	if awardedBeforeRoll != 0 || !cappedBeforeRoll {
		t.Fatalf("before 04:00 JST must stay capped, got awarded=%d capped=%v", awardedBeforeRoll, cappedBeforeRoll)
	}

	env.clk.Current = time.Date(2026, 12, 11, 4, 0, 0, 0, jst)
	awardedAfterRoll, cappedAfterRoll, dailyAfterRoll, walletAfterRoll := sendAttempt("ev_prac_after_4am", "practice", false)
	if awardedAfterRoll != 5 || cappedAfterRoll || dailyAfterRoll != 5 || walletAfterRoll != 80 {
		t.Fatalf("after 04:00 JST must reset practice cap, got awarded=%d capped=%v daily=%d wallet=%d",
			awardedAfterRoll, cappedAfterRoll, dailyAfterRoll, walletAfterRoll)
	}
}

func TestAdventureMapTreeLockedRejectionAndBossUnlockHTTP(t *testing.T) {
	env := newTestEnv(t, time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC))
	cookie := loginAndUnlockParent(t, env.srv)

	fetchTree := func() map[string]pdca.UnitStageProgress {
		req := httptest.NewRequest(http.MethodGet, "/api/v1/curriculum/tree", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET tree status = %d", rec.Code)
		}
		var resp struct {
			Units []pdca.UnitStageProgress `json:"units"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
			t.Fatalf("unmarshal tree: %v", err)
		}
		out := make(map[string]pdca.UnitStageProgress, len(resp.Units))
		for _, u := range resp.Units {
			out[u.ID] = u
		}
		return out
	}

	unitsBefore := fetchTree()
	if !unitsBefore["math-u1"].Unlocked || unitsBefore["math-u1"].StageStatus != pdca.StageActive || unitsBefore["math-u1"].TotalCount != 5 {
		t.Fatalf("unexpected initial math-u1: %+v", unitsBefore["math-u1"])
	}
	if unitsBefore["math-u2"].Unlocked || unitsBefore["math-u2"].StageStatus != pdca.StageLocked {
		t.Fatalf("expected math-u2 locked initially: %+v", unitsBefore["math-u2"])
	}

	lockedReqBody := bytes.NewBufferString(`{"subject_id":"math","unit_id":"math-u2","mode":"crown_test"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/v1/pdca/sessions", lockedReqBody)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for locked stage math-u2, got %d body=%s", rec.Code, rec.Body.String())
	}

	u1BossBody := bytes.NewBufferString(`{"subject_id":"math","unit_id":"math-u1","mode":"crown_test"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/pdca/sessions", u1BossBody)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("math-u1 crown_test status = %d body=%s", rec.Code, rec.Body.String())
	}
	var sess pdca.PlaySession
	if err := json.Unmarshal(rec.Body.Bytes(), &sess); err != nil {
		t.Fatalf("unmarshal session: %v", err)
	}
	if len(sess.Questions) < 5 {
		t.Fatalf("expected >=5 questions for math-u1 boss, got %d", len(sess.Questions))
	}

	attempts := make([]map[string]any, 0, len(sess.Questions))
	for i, q := range sess.Questions {
		attempts = append(attempts, map[string]any{
			"client_event_id": "ev_map_u1_" + string(rune('a'+i)),
			"session_id":      sess.SessionID,
			"question_id":     q.ID,
			"skill_id":        q.SkillID,
			"subject_id":      q.SubjectID,
			"mode":            "crown_test",
			"selected_id":     q.AnswerID,
			"expected_id":     q.AnswerID,
			"is_correct":      true,
			"response_ms":     1800,
			"answered_at":     env.clk.Now().Format(time.RFC3339),
		})
	}
	batchBody, _ := json.Marshal(map[string]any{"attempts": attempts})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/pdca/attempts/batch", bytes.NewReader(batchBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("attempt batch status = %d body=%s", rec.Code, rec.Body.String())
	}

	unitsAfter := fetchTree()
	if !unitsAfter["math-u1"].BossCleared || unitsAfter["math-u1"].StageStatus != pdca.StageCleared {
		t.Fatalf("expected math-u1 cleared after boss: %+v", unitsAfter["math-u1"])
	}
	if !unitsAfter["math-u2"].Unlocked || unitsAfter["math-u2"].StageStatus != pdca.StageActive {
		t.Fatalf("expected math-u2 unlocked after math-u1 boss clear: %+v", unitsAfter["math-u2"])
	}

	u2PracticeBody := bytes.NewBufferString(`{"subject_id":"math","unit_id":"math-u2","mode":"practice"}`)
	req = httptest.NewRequest(http.MethodPost, "/api/v1/pdca/sessions", u2PracticeBody)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 for unlocked math-u2 practice, got %d body=%s", rec.Code, rec.Body.String())
	}
}

func TestHealthEndpoints(t *testing.T) {
	srv, _ := newTestServer(t)

	for _, path := range []string{"/api/v1/health", "/healthz"} {
		t.Run(path, func(t *testing.T) {
			rec := httptest.NewRecorder()
			srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
			if rec.Code != http.StatusOK {
				t.Fatalf("GET %s status = %d, want 200 (body=%s)", path, rec.Code, rec.Body.String())
			}
			var got map[string]string
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatalf("GET %s unmarshal response: %v (body=%s)", path, err, rec.Body.String())
			}
			want := map[string]string{
				"status":       "ok",
				"storage_mode": "local",
				"db_mode":      "memory",
				"line_mode":    "preview_stub",
			}
			for key, wantVal := range want {
				if got[key] != wantVal {
					t.Fatalf("GET %s %s = %q, want %q (full=%v)", path, key, got[key], wantVal, got)
				}
			}
		})
	}
}

func TestAudioManifestAndClipServing(t *testing.T) {
	contentDir := t.TempDir()
	audioDir := filepath.Join(contentDir, "audio")
	hauDir := filepath.Join(audioDir, "hau")
	if err := os.MkdirAll(hauDir, 0o750); err != nil {
		t.Fatalf("mkdir audio dir: %v", err)
	}
	manifestJSON := []byte(`{"version":1,"generated_at":"","voices":["hau"],"clips":{"hau":["7c17ae7f876906d0"]}}`)
	if err := os.WriteFile(filepath.Join(audioDir, "manifest.json"), manifestJSON, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(audioDir, "secret.json"), []byte(`{"denied":true}`), 0o600); err != nil {
		t.Fatalf("write secret json: %v", err)
	}
	if err := os.WriteFile(filepath.Join(hauDir, "manifest.json"), []byte(`{"nested":true}`), 0o600); err != nil {
		t.Fatalf("write nested manifest: %v", err)
	}
	mp3Bytes := []byte("ID3\x03\x00\x00\x00\x00\x00\x00fake-mp3-payload-bytes")
	if err := os.WriteFile(filepath.Join(hauDir, "7c17ae7f876906d0.mp3"), mp3Bytes, 0o600); err != nil {
		t.Fatalf("write mp3: %v", err)
	}

	repo, err := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	if err != nil {
		t.Fatalf("load content: %v", err)
	}
	clk := &platform.FixedClock{Current: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	rng := platform.CryptoRandom{}
	cfg := platform.Config{
		ContentDir:      contentDir,
		StorageMode:     "local",
		LocalStorageDir: t.TempDir(),
		PublicBaseURL:   "http://localhost:8080",
	}
	storage, err := platform.NewStorage(cfg, clk)
	if err != nil {
		t.Fatalf("storage: %v", err)
	}
	pdcaEngine := pdca.NewEngine(repo, pdca.NewMemoryStore(), clk, rng)
	analyticsSvc := analytics.NewService(repo, pdcaEngine)
	rewardSvc := reward.NewService(repo, reward.NewMemoryStore(), pdcaEngine, clk, rng)
	famStore := family.NewMemoryStore()
	authSvc := family.NewAuthService(famStore, clk, rng, false)
	notifier := &platform.StubNotifier{}
	srv := httpapi.NewServer(httpapi.Dependencies{
		Config:       cfg,
		Clock:        clk,
		DBMode:       "memory",
		Storage:      storage,
		Notifier:     notifier,
		Curriculum:   repo,
		PDCA:         pdcaEngine,
		Analytics:    analyticsSvc,
		Reward:       rewardSvc,
		Auth:         authSvc,
		FamilyReport: family.NewReportService(famStore, analyticsSvc, notifier, storage, clk, rng, cfg.PublicBaseURL),
	})

	rec := httptest.NewRecorder()
	srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/content/audio/manifest.json", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("GET manifest.json status = %d, want 200 (body=%s)", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json; charset=utf-8" {
		t.Fatalf("manifest Content-Type = %q, want application/json; charset=utf-8", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Fatalf("manifest Cache-Control = %q, want public, max-age=300", cc)
	}
	if nosniff := rec.Header().Get("X-Content-Type-Options"); nosniff != "nosniff" {
		t.Fatalf("manifest X-Content-Type-Options = %q, want nosniff", nosniff)
	}

	for _, blocked := range []string{"/content/audio/secret.json", "/content/audio/hau/manifest.json"} {
		rec = httptest.NewRecorder()
		srv.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, blocked, nil))
		if rec.Code != http.StatusNotFound {
			t.Fatalf("GET %s status = %d, want 404", blocked, rec.Code)
		}
	}

	clipReq := httptest.NewRequest(http.MethodGet, "/content/audio/hau/7c17ae7f876906d0.mp3", nil)
	clipReq.Header.Set("Range", "bytes=0-9")
	rec = httptest.NewRecorder()
	srv.ServeHTTP(rec, clipReq)
	if rec.Code != http.StatusPartialContent {
		t.Fatalf("Range GET clip status = %d, want 206", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "audio/mpeg" {
		t.Fatalf("clip Content-Type = %q, want audio/mpeg", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "public, max-age=86400" {
		t.Fatalf("clip Cache-Control = %q, want public, max-age=86400", cc)
	}
	if rec.Body.Len() != 10 {
		t.Fatalf("Range GET clip len = %d, want 10", rec.Body.Len())
	}
}
