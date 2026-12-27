package family_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/analytics"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
)

type fixedClock struct {
	current time.Time
}

func (c *fixedClock) Now() time.Time          { return c.current }
func (c *fixedClock) Advance(d time.Duration) { c.current = c.current.Add(d) }

type stubRandom struct {
	seq byte
}

func (r *stubRandom) Bytes(n int) ([]byte, error) {
	out := make([]byte, n)
	for i := range out {
		r.seq++
		out[i] = r.seq
	}
	return out, nil
}

func (r *stubRandom) NewID(prefix string) string {
	r.seq++
	return fmt.Sprintf("%s_%04d", prefix, r.seq)
}

type stubNotifier struct{}

func (stubNotifier) Mode() string { return "preview_stub" }

func (stubNotifier) PushMessage(_ context.Context, _ string, _ string) (string, string, error) {
	return "preview_stub", "preview_saved", nil
}

type stubSummaryReader struct {
	summary       analytics.DailyPositiveSummary
	lastChildID   string
	lastTargetDay string
	lastDayOf     func(time.Time) string
}

func (s *stubSummaryReader) BuildDailyPositiveSummaryForDay(_ context.Context, childID, targetDay string, dayOf func(time.Time) string) (analytics.DailyPositiveSummary, error) {
	s.lastChildID = childID
	s.lastTargetDay = targetDay
	s.lastDayOf = dayOf
	return s.summary, nil
}

func TestFamilyAuthAndParentPIN(t *testing.T) {
	ctx := context.Background()
	clk := &fixedClock{current: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	auth := family.NewAuthService(family.NewMemoryStore(), clk, &stubRandom{}, false)

	_, err := auth.BootstrapAccount(ctx, "parent@example.com", "test-pass-xyz", "2580", "ひまり")
	if err != nil {
		t.Fatalf("bootstrap failed: %v", err)
	}

	if _, _, err := auth.Login(ctx, "parent@example.com", "wrong"); err == nil {
		t.Fatal("expected login with wrong password to fail")
	}

	token, _, err := auth.Login(ctx, "parent@example.com", "test-pass-xyz")
	if err != nil {
		t.Fatalf("login failed: %v", err)
	}

	if _, err := auth.VerifyParentPIN(ctx, token, "0000"); err == nil {
		t.Fatal("expected wrong parent PIN to fail")
	}
	view, err := auth.VerifyParentPIN(ctx, token, "2580")
	if err != nil || !view.ParentUnlocked {
		t.Fatalf("expected parent PIN verification to succeed, got %+v err=%v", view, err)
	}

	clk.Advance(31 * time.Minute)
	sess, _, ok, _ := auth.ResolveSession(ctx, token)
	if !ok || auth.IsParentUnlocked(sess) {
		t.Fatal("expected parent PIN unlock to expire after 30 minutes")
	}
}

func TestTwoLayerLineReportIsStrictlyPositive(t *testing.T) {
	ctx := context.Background()
	clk := &fixedClock{current: time.Date(2026, 12, 1, 19, 0, 0, 0, time.UTC)}
	store := family.NewMemoryStore()
	reader := &stubSummaryReader{
		summary: analytics.DailyPositiveSummary{
			TodayAttempts:      8,
			NewlyClearedLabels: []string{"あ", "い"},
			RevengeLabels:      []string{"ひらがな「ぬ」"},
			BestHandwritingURL: "/api/v1/assets/handwriting/c1/best.png",
			BestHandwritingChr: "あ",
			TopConfusionHint:   "「ぬ」と「め」の見分けにチャレンジ中！",
		},
	}
	svc := family.NewReportService(store, reader, stubNotifier{}, clk, &stubRandom{}, "https://fuwastudy.example.com")
	rec, err := svc.SendDailyReport(ctx, family.Account{ID: "fam1", ChildID: "c1", ChildName: "ひまり"})
	if err != nil {
		t.Fatalf("SendDailyReport failed: %v", err)
	}

	requiredSections := []string{"🌟 きょうのがんばり", "✍️ きょういちばん上手な手書き", "🔍 いま挑戦中", "▶ パパ・ママ専用くわしい分析", "https://fuwastudy.example.com/?parent=1"}
	for _, sec := range requiredSections {
		if !strings.Contains(rec.MessageText, sec) {
			t.Errorf("LINE report missing required section %q:\n%s", sec, rec.MessageText)
		}
	}

	forbiddenRawOrNegative := []string{"❌", "不正解", "できなかった", "苦手", "ms", "%"}
	for _, bad := range forbiddenRawOrNegative {
		if strings.Contains(rec.MessageText, bad) {
			t.Errorf("LINE report must not expose raw/negative token %q:\n%s", bad, rec.MessageText)
		}
	}
}

func TestLearningDayBoundariesAndDST(t *testing.T) {
	jst, err := time.LoadLocation("Asia/Tokyo")
	if err != nil {
		t.Fatalf("load Asia/Tokyo: %v", err)
	}
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatalf("load America/New_York: %v", err)
	}

	cases := []struct {
		name     string
		now      time.Time
		tz       string
		rollover int
		want     string
		wantErr  bool
	}{
		{
			name:     "tokyo_before_rollover_035959",
			now:      time.Date(2026, 12, 10, 3, 59, 59, 0, jst),
			tz:       "Asia/Tokyo",
			rollover: 4,
			want:     "2026-12-09",
		},
		{
			name:     "tokyo_exact_rollover_040000",
			now:      time.Date(2026, 12, 10, 4, 0, 0, 0, jst),
			tz:       "Asia/Tokyo",
			rollover: 4,
			want:     "2026-12-10",
		},
		{
			name:     "utc_crossover_before_jst_0400",
			now:      time.Date(2026, 12, 9, 18, 59, 59, 0, time.UTC),
			tz:       "Asia/Tokyo",
			rollover: 4,
			want:     "2026-12-09",
		},
		{
			name:     "utc_crossover_at_jst_0400",
			now:      time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC),
			tz:       "Asia/Tokyo",
			rollover: 4,
			want:     "2026-12-10",
		},
		{
			name:     "year_boundary_rollback",
			now:      time.Date(2027, 1, 1, 3, 59, 59, 0, jst),
			tz:       "Asia/Tokyo",
			rollover: 4,
			want:     "2026-12-31",
		},
		{
			name:     "leap_year_march_rollback",
			now:      time.Date(2024, 3, 1, 3, 59, 59, 0, jst),
			tz:       "Asia/Tokyo",
			rollover: 4,
			want:     "2024-02-29",
		},
		{
			name:     "dst_spring_forward_before_0400",
			now:      time.Date(2026, 3, 8, 3, 59, 59, 0, ny),
			tz:       "America/New_York",
			rollover: 4,
			want:     "2026-03-07",
		},
		{
			name:     "dst_spring_forward_at_0400",
			now:      time.Date(2026, 3, 8, 4, 0, 0, 0, ny),
			tz:       "America/New_York",
			rollover: 4,
			want:     "2026-03-08",
		},
		{
			name:     "dst_fall_back_before_0400",
			now:      time.Date(2026, 11, 1, 3, 59, 59, 0, ny),
			tz:       "America/New_York",
			rollover: 4,
			want:     "2026-10-31",
		},
		{
			name:     "dst_fall_back_at_0400",
			now:      time.Date(2026, 11, 1, 4, 0, 0, 0, ny),
			tz:       "America/New_York",
			rollover: 4,
			want:     "2026-11-01",
		},
		{
			name:     "empty_timezone_defaults_to_tokyo",
			now:      time.Date(2026, 12, 9, 19, 0, 0, 0, time.UTC),
			tz:       "",
			rollover: 4,
			want:     "2026-12-10",
		},
		{
			name:     "invalid_timezone_errors",
			now:      time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC),
			tz:       "Invalid/Zone",
			rollover: 4,
			wantErr:  true,
		},
		{
			name:     "invalid_rollover_negative",
			now:      time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC),
			tz:       "Asia/Tokyo",
			rollover: -1,
			wantErr:  true,
		},
		{
			name:     "invalid_rollover_24",
			now:      time.Date(2026, 12, 10, 10, 0, 0, 0, time.UTC),
			tz:       "Asia/Tokyo",
			rollover: 24,
			wantErr:  true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := family.LearningDay(tc.now, tc.tz, tc.rollover)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("LearningDay = %q, want %q", got, tc.want)
			}
		})
	}

	fallback := family.LearningDayOrDefault(time.Date(2026, 12, 9, 18, 59, 59, 0, time.UTC), "Invalid/Zone", 99)
	if fallback != "2026-12-09" {
		t.Fatalf("LearningDayOrDefault fallback = %q, want 2026-12-09", fallback)
	}

	nextStart, err := family.NextLearningDayStart(time.Date(2026, 3, 7, 20, 0, 0, 0, ny), "America/New_York", 4)
	if err != nil {
		t.Fatalf("NextLearningDayStart failed: %v", err)
	}
	wantNext := time.Date(2026, 3, 8, 4, 0, 0, 0, ny)
	if !nextStart.Equal(wantNext) {
		t.Fatalf("NextLearningDayStart = %v, want %v", nextStart, wantNext)
	}

	gapFromPrev, err := family.NextLearningDayStart(time.Date(2026, 3, 7, 20, 0, 0, 0, ny), "America/New_York", 2)
	if err != nil {
		t.Fatalf("NextLearningDayStart DST gap from prev evening: %v", err)
	}
	wantGap := time.Date(2026, 3, 8, 3, 0, 0, 0, ny)
	if !gapFromPrev.Equal(wantGap) {
		t.Fatalf("NextLearningDayStart DST gap = %v, want %v", gapFromPrev, wantGap)
	}
	if gotDay, err := family.LearningDay(gapFromPrev, "America/New_York", 2); err != nil || gotDay != "2026-03-08" {
		t.Fatalf("LearningDay(gapFromPrev) = %q err=%v, want 2026-03-08", gotDay, err)
	}

	gapFromEarlyMorning, err := family.NextLearningDayStart(time.Date(2026, 3, 8, 1, 30, 0, 0, ny), "America/New_York", 2)
	if err != nil {
		t.Fatalf("NextLearningDayStart DST gap from 01:30 EST: %v", err)
	}
	if !gapFromEarlyMorning.Equal(wantGap) || !gapFromEarlyMorning.After(time.Date(2026, 3, 8, 1, 30, 0, 0, ny)) {
		t.Fatalf("NextLearningDayStart from 01:30 EST = %v, want %v", gapFromEarlyMorning, wantGap)
	}
}

func TestMultiChildAutoRegistrationAndCrossFamilyGuard(t *testing.T) {
	ctx := context.Background()
	clk := &fixedClock{current: time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)}
	store := family.NewMemoryStore()
	rng := &stubRandom{}
	auth := family.NewAuthService(store, clk, rng, false)

	pwHash, _ := family.HashSecret("pass-1", rng.Bytes)
	pinHash, _ := family.HashSecret("1234", rng.Bytes)
	if err := store.UpsertAccount(ctx, family.Account{
		ID:            "fam_a",
		Email:         "a@example.com",
		PasswordHash:  pwHash,
		ParentPINHash: pinHash,
		ChildID:       "child_a1",
		ChildName:     "ひまり",
		StartedAt:     clk.Now(),
	}); err != nil {
		t.Fatalf("upsert fam_a: %v", err)
	}
	if err := store.UpsertAccount(ctx, family.Account{
		ID:            "fam_b",
		Email:         "b@example.com",
		PasswordHash:  pwHash,
		ParentPINHash: pinHash,
		ChildID:       "child_b1",
		ChildName:     "ゆうと",
		StartedAt:     clk.Now(),
	}); err != nil {
		t.Fatalf("upsert fam_b: %v", err)
	}

	tokenA, accA, err := auth.Login(ctx, "a@example.com", "pass-1")
	if err != nil {
		t.Fatalf("login a: %v", err)
	}
	childrenA, err := auth.ListChildren(ctx, accA)
	if err != nil || len(childrenA) != 1 || childrenA[0].ID != "child_a1" {
		t.Fatalf("expected auto-registered child_a1, got %+v err=%v", childrenA, err)
	}

	childA2, err := auth.CreateChild(ctx, accA, "そうた", "lavender")
	if err != nil {
		t.Fatalf("create child a2: %v", err)
	}
	if childA2.FamilyID != "fam_a" || childA2.ThemeID != "lavender" {
		t.Fatalf("unexpected childA2: %+v", childA2)
	}

	if _, err := auth.CreateChild(ctx, accA, "   ", "sky"); err == nil {
		t.Fatal("expected blank child name to fail")
	}
	if _, err := auth.CreateChild(ctx, accA, "はる", "invalid_theme"); err == nil {
		t.Fatal("expected invalid theme to fail")
	}

	if _, err := auth.SwitchActiveChild(ctx, tokenA, accA, childA2.ID); err != nil {
		t.Fatalf("switch to same-family child failed: %v", err)
	}
	sessA, _, ok, err := auth.ResolveSession(ctx, tokenA)
	if err != nil || !ok || sessA.ActiveChildID != childA2.ID {
		t.Fatalf("expected active child %s, got %+v ok=%v err=%v", childA2.ID, sessA, ok, err)
	}

	if _, err := auth.SwitchActiveChild(ctx, tokenA, accA, "child_b1"); err == nil {
		t.Fatal("expected cross-family child switch to be rejected")
	}
}

func TestLineReportUsesFamilyLearningDayBoundary(t *testing.T) {
	ctx := context.Background()
	clk := &fixedClock{current: time.Date(2026, 12, 9, 18, 59, 59, 0, time.UTC)}
	store := family.NewMemoryStore()
	reader := &stubSummaryReader{}
	svc := family.NewReportService(store, reader, stubNotifier{}, clk, &stubRandom{}, "https://fuwastudy.example.com")

	acc := family.Account{
		ID:              "fam1",
		ChildID:         "c1",
		ChildName:       "ひまり",
		Timezone:        "Asia/Tokyo",
		DayRolloverHour: 4,
	}
	recBefore, err := svc.BuildPreviewForChild(ctx, acc, family.ChildProfile{ID: "c2", FamilyID: "fam1", Name: "そうた"})
	if err != nil {
		t.Fatalf("BuildPreviewForChild before rollover: %v", err)
	}
	if recBefore.Date != "2026-12-09" {
		t.Fatalf("report date before 04:00 JST = %q, want 2026-12-09", recBefore.Date)
	}
	if reader.lastChildID != "c2" || reader.lastTargetDay != "2026-12-09" || reader.lastDayOf == nil {
		t.Fatalf("summary reader received unexpected args: child=%q day=%q", reader.lastChildID, reader.lastTargetDay)
	}
	if got := reader.lastDayOf(time.Date(2026, 12, 9, 18, 59, 59, 0, time.UTC)); got != "2026-12-09" {
		t.Fatalf("dayOf callback before 04:00 JST = %q, want 2026-12-09", got)
	}
	if !strings.Contains(recBefore.MessageText, "そうた") {
		t.Fatalf("expected active child name in report message:\n%s", recBefore.MessageText)
	}

	clk.Advance(time.Second)
	recAfter, err := svc.BuildPreviewForChild(ctx, acc, family.ChildProfile{ID: "c2", FamilyID: "fam1", Name: "そうた"})
	if err != nil {
		t.Fatalf("BuildPreviewForChild after rollover: %v", err)
	}
	if recAfter.Date != "2026-12-10" || reader.lastTargetDay != "2026-12-10" {
		t.Fatalf("report date at 04:00 JST = %q (target=%q), want 2026-12-10", recAfter.Date, reader.lastTargetDay)
	}
}
