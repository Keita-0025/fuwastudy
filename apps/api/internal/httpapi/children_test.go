package httpapi_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
)

func TestRenameChildProfileHTTP(t *testing.T) {
	env := newTestEnv(t, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))
	rng := platform.CryptoRandom{}
	pwHash, _ := family.HashSecret("other-pw", rng.Bytes)
	pinHash, _ := family.HashSecret("9999", rng.Bytes)
	if err := env.famStore.UpsertAccount(context.Background(), family.Account{
		ID:              "fam_other",
		Email:           "other@example.com",
		PasswordHash:    pwHash,
		ParentPINHash:   pinHash,
		ChildID:         "child_other_family",
		ChildName:       "ゆうと",
		Timezone:        "Asia/Tokyo",
		DayRolloverHour: 4,
		StartedAt:       env.clk.Now(),
	}); err != nil {
		t.Fatalf("upsert other family: %v", err)
	}
	if err := env.famStore.CreateChild(context.Background(), family.ChildProfile{
		ID:        "child_other_family",
		FamilyID:  "fam_other",
		Name:      "ゆうと",
		ThemeID:   "sky",
		StartedAt: env.clk.Now(),
		CreatedAt: env.clk.Now(),
	}); err != nil {
		t.Fatalf("create other family child: %v", err)
	}

	patchChild := func(c *http.Cookie, childID string, rawBody string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/parent/children/"+childID, bytes.NewBufferString(rawBody))
		if c != nil {
			req.AddCookie(c)
		}
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		return rec
	}

	if rec := patchChild(nil, "child_primary", `{"name":"あかり"}`); rec.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated PATCH = %d, want 401", rec.Code)
	}

	loginBody, _ := json.Marshal(map[string]string{"email": "mom@example.com", "password": "pw-unit-test"})
	rec := httptest.NewRecorder()
	env.srv.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(loginBody)))
	if rec.Code != http.StatusOK {
		t.Fatalf("login status = %d", rec.Code)
	}
	lockedCookie := rec.Result().Cookies()[0]

	if rec = patchChild(lockedCookie, "child_primary", `{"name":"あかり"}`); rec.Code != http.StatusForbidden {
		t.Fatalf("PATCH without parent PIN = %d, want 403", rec.Code)
	}

	cookie := loginAndUnlockParent(t, env.srv)

	rec = patchChild(cookie, "child_primary", `{"name":"  あかり  "}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename primary status = %d body=%s", rec.Code, rec.Body.String())
	}
	var renamedPrimary family.ChildProfile
	if err := json.Unmarshal(rec.Body.Bytes(), &renamedPrimary); err != nil {
		t.Fatalf("decode renamed primary: %v", err)
	}
	if renamedPrimary.ID != "child_primary" || renamedPrimary.Name != "あかり" {
		t.Fatalf("unexpected renamed primary: %+v", renamedPrimary)
	}

	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/session", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET session status = %d", rec.Code)
	}
	var sessView family.AuthSessionView
	if err := json.Unmarshal(rec.Body.Bytes(), &sessView); err != nil {
		t.Fatalf("decode session: %v", err)
	}
	if sessView.ChildName != "あかり" || len(sessView.Children) != 1 || sessView.Children[0].Name != "あかり" {
		t.Fatalf("expected session view reflected あかり, got %+v", sessView)
	}

	createBody := `{"name":"そうた","theme_id":"lavender"}`
	req = httptest.NewRequest(http.MethodPost, "/api/v1/parent/children", bytes.NewBufferString(createBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create child2 status = %d body=%s", rec.Code, rec.Body.String())
	}
	var child2 family.ChildProfile
	if err := json.Unmarshal(rec.Body.Bytes(), &child2); err != nil {
		t.Fatalf("decode child2: %v", err)
	}

	rec = patchChild(cookie, child2.ID, `{"name":"りく"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("rename child2 status = %d body=%s", rec.Code, rec.Body.String())
	}

	req = httptest.NewRequest(http.MethodGet, "/api/v1/parent/children", nil)
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET parent children status = %d", rec.Code)
	}
	var listResp struct {
		Children      []family.ChildProfile `json:"children"`
		ActiveChildID string                `json:"active_child_id"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
		t.Fatalf("decode children list: %v", err)
	}
	if len(listResp.Children) != 2 {
		t.Fatalf("unexpected children count after rename: %+v", listResp)
	}
	namesByID := make(map[string]string, len(listResp.Children))
	for _, c := range listResp.Children {
		namesByID[c.ID] = c.Name
	}
	if namesByID["child_primary"] != "あかり" || namesByID[child2.ID] != "りく" {
		t.Fatalf("unexpected children names after rename: %+v", namesByID)
	}

	switchBody, _ := json.Marshal(map[string]string{"child_id": child2.ID})
	req = httptest.NewRequest(http.MethodPost, "/api/v1/auth/active-child", bytes.NewReader(switchBody))
	req.AddCookie(cookie)
	rec = httptest.NewRecorder()
	env.srv.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("switch to renamed child2 status = %d body=%s", rec.Code, rec.Body.String())
	}
	var switchedView family.AuthSessionView
	if err := json.Unmarshal(rec.Body.Bytes(), &switchedView); err != nil {
		t.Fatalf("decode switched session: %v", err)
	}
	if switchedView.ActiveChildID != child2.ID || switchedView.ChildName != "りく" {
		t.Fatalf("expected switched session ChildName=りく, got %+v", switchedView)
	}

	for _, badBody := range []string{
		`{"name":""}`,
		`{"name":"   "}`,
		`{"name":"` + strings.Repeat("あ", 41) + `"}`,
		`{not-json`,
		`{"name":"あかり"} garbage`,
	} {
		if rec = patchChild(cookie, "child_primary", badBody); rec.Code != http.StatusBadRequest {
			t.Fatalf("PATCH invalid body %s = %d, want 400 (resp=%s)", badBody, rec.Code, rec.Body.String())
		}
	}

	for _, missingID := range []string{"child_missing", "child_other_family"} {
		if rec = patchChild(cookie, missingID, `{"name":"テスト"}`); rec.Code != http.StatusNotFound {
			t.Fatalf("PATCH %s = %d, want 404 (resp=%s)", missingID, rec.Code, rec.Body.String())
		}
	}
}

func TestRenameChildProfileHTTPBodyLimitBoundary(t *testing.T) {
	const limit = 4 * 1024 * 1024
	env := newTestEnv(t, time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC))
	cookie := loginAndUnlockParent(t, env.srv)

	patchChild := func(rawBody string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPatch, "/api/v1/parent/children/child_primary", strings.NewReader(rawBody))
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		return rec
	}

	assertPrimaryName := func(want string) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, "/api/v1/parent/children", nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		env.srv.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET parent children status = %d", rec.Code)
		}
		var listResp struct {
			Children []family.ChildProfile `json:"children"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &listResp); err != nil {
			t.Fatalf("decode children list: %v", err)
		}
		for _, c := range listResp.Children {
			if c.ID == "child_primary" {
				if c.Name != want {
					t.Fatalf("child_primary name = %q, want %q", c.Name, want)
				}
				return
			}
		}
		t.Fatalf("child_primary not found in %+v", listResp.Children)
	}

	exactPayload := `{"name":"みお"}`
	exactBody := exactPayload + strings.Repeat(" ", limit-len(exactPayload))
	if len(exactBody) != limit {
		t.Fatalf("exactBody length = %d, want %d", len(exactBody), limit)
	}
	rec := patchChild(exactBody)
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH exact 4 MiB body = %d, want 200 (resp=%s)", rec.Code, rec.Body.String())
	}
	var renamed family.ChildProfile
	if err := json.Unmarshal(rec.Body.Bytes(), &renamed); err != nil {
		t.Fatalf("decode renamed child: %v", err)
	}
	if renamed.Name != "みお" {
		t.Fatalf("renamed name = %q, want みお", renamed.Name)
	}
	assertPrimaryName("みお")

	overPayload := `{"name":"わるい"}`
	cases := []struct {
		name string
		body string
	}{
		{
			name: "4MiB_padded_then_garbage",
			body: overPayload + strings.Repeat(" ", limit-len(overPayload)) + "garbage",
		},
		{
			name: "4MiB_plus_1_padded_json",
			body: overPayload + strings.Repeat(" ", limit+1-len(overPayload)),
		},
		{
			name: "4MiB_plus_1_padded_then_garbage",
			body: overPayload + strings.Repeat(" ", limit+1-len(overPayload)) + "garbage",
		},
		{
			name: "4MiB_plus_1_whitespace_only",
			body: strings.Repeat(" ", limit+1),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := patchChild(tc.body)
			if rec.Code != http.StatusBadRequest {
				t.Fatalf("PATCH %s (len=%d) = %d, want 400 (resp=%s)", tc.name, len(tc.body), rec.Code, rec.Body.String())
			}
			var errResp struct {
				Error string `json:"error"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
				t.Fatalf("decode error response: %v", err)
			}
			if errResp.Error != "invalid request body" {
				t.Fatalf("error message = %q, want %q", errResp.Error, "invalid request body")
			}
			assertPrimaryName("みお")
		})
	}
}
