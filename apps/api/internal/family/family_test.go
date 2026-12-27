package family_test

import (
	"context"
	"errors"
	"fmt"
	"regexp"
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

type stubNotifier struct {
	calls []notifierCall
	err   error
}

type notifierCall struct {
	text     string
	imageURL string
	retryKey string
}

func (s *stubNotifier) Mode() string { return "preview_stub" }

func (s *stubNotifier) PushMessage(_ context.Context, text string, imageURL string, retryKey string) (string, string, error) {
	s.calls = append(s.calls, notifierCall{text: text, imageURL: imageURL, retryKey: retryKey})
	if s.err != nil {
		return "line", "error", s.err
	}
	return "preview_stub", "preview_saved", nil
}

type stubPresigner struct {
	url string
	err error
}

func (p stubPresigner) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	if p.err != nil {
		return "", p.err
	}
	if p.url != "" {
		return p.url, nil
	}
	return "/api/v1/assets/" + key, nil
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
	notifier := &stubNotifier{}
	svc := family.NewReportService(store, reader, notifier, stubPresigner{}, clk, &stubRandom{}, "https://fuwastudy.example.com")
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
	svc := family.NewReportService(store, reader, &stubNotifier{}, stubPresigner{}, clk, &stubRandom{}, "https://fuwastudy.example.com")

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

func TestReportServicePresignsAssetURLWithoutPersistingSignature(t *testing.T) {
	ctx := context.Background()
	clk := &fixedClock{current: time.Date(2026, 12, 18, 11, 0, 0, 0, time.UTC)}
	store := family.NewMemoryStore()
	reader := &stubSummaryReader{
		summary: analytics.DailyPositiveSummary{
			TodayAttempts:      5,
			BestHandwritingURL: "/api/v1/assets/handwriting/c1/hw1.png",
			BestHandwritingChr: "あ",
		},
	}
	presignedURL := "https://acct.r2.cloudflarestorage.com/bucket/handwriting/c1/hw1.png?X-Amz-Algorithm=AWS4-HMAC-SHA256&X-Amz-Signature=sig123"
	notifier := &stubNotifier{}
	svc := family.NewReportService(store, reader, notifier, stubPresigner{url: presignedURL}, clk, &stubRandom{}, "https://fuwastudy.example.com")

	rec, err := svc.SendDailyReport(ctx, family.Account{ID: "fam1", ChildID: "c1", ChildName: "ひまり"})
	if err != nil {
		t.Fatalf("SendDailyReport failed: %v", err)
	}
	if len(notifier.calls) != 1 || notifier.calls[0].imageURL != presignedURL {
		t.Fatalf("expected presigned URL to be sent to LINE notifier, got %+v", notifier.calls)
	}
	if rec.BestHandwritingURL != "/api/v1/assets/handwriting/c1/hw1.png" || strings.Contains(rec.BestHandwritingURL, "X-Amz-Signature") {
		t.Fatalf("persisted/returned BestHandwritingURL must never contain presigned signature: %q", rec.BestHandwritingURL)
	}
	history, err := store.ListLineReports(ctx, "fam1")
	if err != nil || len(history) != 1 || history[0].BestHandwritingURL != "/api/v1/assets/handwriting/c1/hw1.png" {
		t.Fatalf("history must store original asset path without signature, got %+v err=%v", history, err)
	}
}

func TestReportServiceFrequencyRulesAndScheduledIdempotency(t *testing.T) {
	ctx := context.Background()
	uuidV4Re := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	satJST := time.Date(2026, 12, 19, 11, 0, 0, 0, time.UTC)
	sunJST := time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)
	monJST := time.Date(2026, 12, 21, 11, 0, 0, 0, time.UTC)

	store := family.NewMemoryStore()
	for _, acc := range []family.Account{
		{ID: "fam_daily", Email: "d@example.com", ChildID: "c_daily", ChildName: "あかり", Timezone: "Asia/Tokyo", DayRolloverHour: 4, LineReportFrequency: family.LineFrequencyDaily},
		{ID: "fam_weekdays", Email: "w@example.com", ChildID: "c_weekdays", ChildName: "みなと", Timezone: "Asia/Tokyo", DayRolloverHour: 4, LineReportFrequency: family.LineFrequencyWeekdays},
		{ID: "fam_weekly", Email: "wk@example.com", ChildID: "c_weekly", ChildName: "ゆい", Timezone: "Asia/Tokyo", DayRolloverHour: 4, LineReportFrequency: family.LineFrequencyWeekly},
		{ID: "fam_off", Email: "o@example.com", ChildID: "c_off", ChildName: "りく", Timezone: "Asia/Tokyo", DayRolloverHour: 4, LineReportFrequency: family.LineFrequencyOff},
	} {
		if err := store.UpsertAccount(ctx, acc); err != nil {
			t.Fatalf("upsert %s: %v", acc.ID, err)
		}
	}

	clk := &fixedClock{current: satJST}
	notifier := &stubNotifier{}
	svc := family.NewReportService(store, &stubSummaryReader{}, notifier, stubPresigner{}, clk, &stubRandom{}, "https://fuwastudy.example.com")

	resSat, err := svc.RunDailyJob(ctx)
	if err != nil {
		t.Fatalf("RunDailyJob Saturday: %v", err)
	}
	if resSat.SentCount != 1 || resSat.SkippedFrequencyCount != 3 || resSat.SkippedDuplicateCount != 0 {
		t.Fatalf("Saturday job unexpected result: %+v", resSat)
	}
	if !uuidV4Re.MatchString(notifier.calls[0].retryKey) {
		t.Fatalf("scheduled retryKey is not UUIDv4: %q", notifier.calls[0].retryKey)
	}

	resSatDup, err := svc.RunDailyJob(ctx)
	if err != nil {
		t.Fatalf("RunDailyJob Saturday repeat: %v", err)
	}
	if resSatDup.SentCount != 0 || resSatDup.SkippedDuplicateCount != 1 || resSatDup.SkippedFrequencyCount != 3 {
		t.Fatalf("Saturday duplicate job unexpected result: %+v", resSatDup)
	}

	offAcc, _, _ := store.GetAccountByID(ctx, "fam_off")
	if _, err := svc.SendDailyReport(ctx, offAcc); err != nil {
		t.Fatalf("manual test send must still work when frequency=off: %v", err)
	}

	clk.current = sunJST
	notifier.err = errors.New("temporary network glitch")
	resSunFail, err := svc.RunDailyJob(ctx)
	if err == nil || resSunFail.FailedCount != 2 {
		t.Fatalf("Sunday failed job expected 2 failures (daily+weekly), got %+v err=%v", resSunFail, err)
	}
	failedKeyDaily := notifier.calls[len(notifier.calls)-2].retryKey
	failedKeyWeekly := notifier.calls[len(notifier.calls)-1].retryKey

	notifier.err = nil
	resSunRetry, err := svc.RunDailyJob(ctx)
	if err != nil {
		t.Fatalf("Sunday retry job failed: %v", err)
	}
	if resSunRetry.SentCount != 2 || resSunRetry.SkippedFrequencyCount != 2 {
		t.Fatalf("Sunday retry unexpected result: %+v", resSunRetry)
	}
	retryKeyDaily := notifier.calls[len(notifier.calls)-2].retryKey
	retryKeyWeekly := notifier.calls[len(notifier.calls)-1].retryKey
	if retryKeyDaily != failedKeyDaily || retryKeyWeekly != failedKeyWeekly {
		t.Fatalf("retry must reuse deterministic X-Line-Retry-Key: got (%q,%q) want (%q,%q)",
			retryKeyDaily, retryKeyWeekly, failedKeyDaily, failedKeyWeekly)
	}

	clk.current = monJST
	resMon, err := svc.RunDailyJob(ctx)
	if err != nil {
		t.Fatalf("Monday job failed: %v", err)
	}
	if resMon.SentCount != 2 || resMon.SkippedFrequencyCount != 2 {
		t.Fatalf("Monday expected daily+weekdays (2 sent, 2 skipped), got %+v", resMon)
	}

	if _, err := svc.UpdateLineReportFrequency(ctx, "fam_daily", "invalid"); !errors.Is(err, family.ErrInvalidLineReportFrequency) {
		t.Fatalf("expected ErrInvalidLineReportFrequency, got %v", err)
	}
	if saved, err := svc.UpdateLineReportFrequency(ctx, "fam_daily", family.LineFrequencyWeekdays); err != nil || saved != family.LineFrequencyWeekdays {
		t.Fatalf("UpdateLineReportFrequency failed: saved=%q err=%v", saved, err)
	}
}

type dynamicPresigner struct {
	keys  []string
	count int
}

func (p *dynamicPresigner) PresignGet(_ context.Context, key string, _ time.Duration) (string, error) {
	p.count++
	p.keys = append(p.keys, key)
	return fmt.Sprintf("https://r2.example.com/%s?X-Amz-Signature=sig%d", key, p.count), nil
}

type retryConflictNotifier struct {
	calls          []notifierCall
	acceptedByKey  map[string]string
	loseFirstReply bool
}

func (n *retryConflictNotifier) Mode() string { return "line" }

func (n *retryConflictNotifier) PushMessage(_ context.Context, text string, imageURL string, retryKey string) (string, string, error) {
	n.calls = append(n.calls, notifierCall{text: text, imageURL: imageURL, retryKey: retryKey})
	if n.acceptedByKey == nil {
		n.acceptedByKey = make(map[string]string)
	}
	if _, exists := n.acceptedByKey[retryKey]; exists {
		return "line", "sent", nil
	}
	n.acceptedByKey[retryKey] = text
	if n.loseFirstReply {
		return "line", "error", errors.New("connection reset after LINE accepted request")
	}
	return "line", "sent", nil
}

func TestScheduledRetryReusesInitialMessageAndPresignsFreshImageURL(t *testing.T) {
	ctx := context.Background()
	clk := &fixedClock{current: time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)}
	store := family.NewMemoryStore()
	if err := store.UpsertAccount(ctx, family.Account{
		ID:                  "fam_retry",
		Email:               "retry@example.com",
		ChildID:             "c_retry",
		ChildName:           "ひまり",
		Timezone:            "Asia/Tokyo",
		DayRolloverHour:     4,
		LineReportFrequency: family.LineFrequencyDaily,
	}); err != nil {
		t.Fatalf("upsert account: %v", err)
	}

	reader := &stubSummaryReader{
		summary: analytics.DailyPositiveSummary{
			TodayAttempts:      1,
			BestHandwritingURL: "/api/v1/assets/handwriting/c_retry/hw1.png",
			BestHandwritingChr: "あ",
			TopConfusionHint:   "「あ」の れんしゅうに チャレンジ中！",
		},
	}
	presigner := &dynamicPresigner{}
	notifier := &retryConflictNotifier{loseFirstReply: true}
	svc := family.NewReportService(store, reader, notifier, presigner, clk, &stubRandom{}, "https://fuwastudy.example.com")

	res1, err := svc.RunDailyJob(ctx)
	if err == nil || res1.FailedCount != 1 {
		t.Fatalf("expected first attempt to fail on lost response, got %+v err=%v", res1, err)
	}
	if len(notifier.calls) != 1 {
		t.Fatalf("expected 1 notifier call on first run, got %d", len(notifier.calls))
	}
	initialText := notifier.calls[0].text
	initialRetryKey := notifier.calls[0].retryKey
	if !strings.Contains(initialText, "1もん") {
		t.Fatalf("expected initial message to mention 1 question:\n%s", initialText)
	}
	if notifier.calls[0].imageURL != "https://r2.example.com/handwriting/c_retry/hw1.png?X-Amz-Signature=sig1" {
		t.Fatalf("unexpected first presigned URL: %q", notifier.calls[0].imageURL)
	}

	reader.summary = analytics.DailyPositiveSummary{
		TodayAttempts:      5,
		BestHandwritingURL: "/api/v1/assets/handwriting/c_retry/hw2.png",
		BestHandwritingChr: "い",
		TopConfusionHint:   "「い」の れんしゅうに チャレンジ中！",
	}

	res2, err := svc.RunDailyJob(ctx)
	if err != nil || res2.SentCount != 1 || res2.LastReport == nil {
		t.Fatalf("expected retry with 409 conflict to succeed, got %+v err=%v", res2, err)
	}
	if len(notifier.calls) != 2 {
		t.Fatalf("expected 2 notifier calls after retry, got %d", len(notifier.calls))
	}
	if notifier.calls[1].retryKey != initialRetryKey {
		t.Fatalf("retryKey mismatch: got %q want %q", notifier.calls[1].retryKey, initialRetryKey)
	}
	if notifier.calls[1].text != initialText {
		t.Fatalf("retry must reuse initial text:\ngot:\n%s\nwant:\n%s", notifier.calls[1].text, initialText)
	}
	if notifier.calls[1].imageURL != "https://r2.example.com/handwriting/c_retry/hw1.png?X-Amz-Signature=sig2" {
		t.Fatalf("retry must re-presign original image key freshly, got %q", notifier.calls[1].imageURL)
	}
	if res2.LastReport.MessageText != initialText {
		t.Fatalf("sent record message_text drifted from delivered initial text:\ngot:\n%s\nwant:\n%s", res2.LastReport.MessageText, initialText)
	}
	if res2.LastReport.BestHandwritingURL != "/api/v1/assets/handwriting/c_retry/hw1.png" || res2.LastReport.BestHandwritingChar != "あ" {
		t.Fatalf("sent record must preserve original handwriting key/char, got url=%q char=%q", res2.LastReport.BestHandwritingURL, res2.LastReport.BestHandwritingChar)
	}

	history, err := store.ListLineReports(ctx, "fam_retry")
	if err != nil || len(history) != 1 {
		t.Fatalf("expected single updated sent record in history, got len=%d err=%v", len(history), err)
	}
	if history[0].Status != "sent" || history[0].MessageText != initialText || history[0].BestHandwritingURL != "/api/v1/assets/handwriting/c_retry/hw1.png" {
		t.Fatalf("persisted history must match initial delivered payload: %+v", history[0])
	}

	res3, err := svc.RunDailyJob(ctx)
	if err != nil || res3.SkippedDuplicateCount != 1 || len(notifier.calls) != 2 {
		t.Fatalf("expected third run to skip duplicate without re-notifying, got %+v calls=%d err=%v", res3, len(notifier.calls), err)
	}
}
