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
	summary analytics.DailyPositiveSummary
}

func (s *stubSummaryReader) BuildDailyPositiveSummary(_ context.Context, _ string, _ time.Time) (analytics.DailyPositiveSummary, error) {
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
