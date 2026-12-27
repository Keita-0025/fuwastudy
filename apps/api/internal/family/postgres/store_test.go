package postgres_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/analytics"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
	familypostgres "github.com/Keita-0025/fuwastudy/apps/api/internal/family/postgres"
	"github.com/jackc/pgx/v5/pgxpool"
)

type pgFixedClock struct{ current time.Time }

func (c *pgFixedClock) Now() time.Time { return c.current }

type pgSeqIDs struct{ n int }

func (g *pgSeqIDs) NewID(prefix string) string {
	g.n++
	return prefix + "_pg_" + time.Unix(int64(g.n), 0).UTC().Format("150405")
}

type pgStubSummary struct{}

func (pgStubSummary) BuildDailyPositiveSummaryForDay(_ context.Context, _, _ string, _ func(time.Time) string) (analytics.DailyPositiveSummary, error) {
	return analytics.DailyPositiveSummary{
		TodayAttempts:      3,
		BestHandwritingURL: "/api/v1/assets/handwriting/child_pg/hw1.png",
		BestHandwritingChr: "あ",
	}, nil
}

type pgStubNotifier struct{ calls int }

func (n *pgStubNotifier) Mode() string { return "line" }

func (n *pgStubNotifier) PushMessage(_ context.Context, _, _, _ string) (string, string, error) {
	n.calls++
	return "line", "sent", nil
}

func TestPostgresLineReportFrequencyAndScheduledIdempotency(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		return
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	defer pool.Close()

	store := familypostgres.NewStore(pool)
	famID := "fam_pg_test_pr7"
	childID := "child_pg_test_pr7"
	_, _ = pool.Exec(ctx, `DELETE FROM families WHERE id = $1`, famID)
	t.Cleanup(func() {
		_, _ = pool.Exec(context.Background(), `DELETE FROM families WHERE id = $1`, famID)
	})

	now := time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)
	if err := store.UpsertAccount(ctx, family.Account{
		ID:              famID,
		Email:           "pg-pr7@example.com",
		PasswordHash:    "scrypt$deadbeef$deadbeef",
		ParentPINHash:   "scrypt$deadbeef$deadbeef",
		ChildID:         childID,
		ChildName:       "ひまり",
		Timezone:        "Asia/Tokyo",
		DayRolloverHour: 4,
		StartedAt:       now,
	}); err != nil {
		t.Fatalf("UpsertAccount: %v", err)
	}
	if err := store.CreateChild(ctx, family.ChildProfile{
		ID:        childID,
		FamilyID:  famID,
		Name:      "ひまり",
		ThemeID:   "sky",
		StartedAt: now,
		CreatedAt: now,
	}); err != nil {
		t.Fatalf("CreateChild: %v", err)
	}

	acc, ok, err := store.GetAccountByID(ctx, famID)
	if err != nil || !ok || acc.LineReportFrequency != family.LineFrequencyDaily {
		t.Fatalf("initial frequency = %q ok=%v err=%v, want daily", acc.LineReportFrequency, ok, err)
	}

	if err := store.UpdateLineReportFrequency(ctx, famID, family.LineFrequencyWeekly); err != nil {
		t.Fatalf("UpdateLineReportFrequency: %v", err)
	}
	acc, ok, err = store.GetAccountByID(ctx, famID)
	if err != nil || !ok || acc.LineReportFrequency != family.LineFrequencyWeekly {
		t.Fatalf("updated frequency = %q ok=%v err=%v, want weekly", acc.LineReportFrequency, ok, err)
	}

	notifier := &pgStubNotifier{}
	clk := &pgFixedClock{current: now}
	svc := family.NewReportService(store, pgStubSummary{}, notifier, nil, clk, &pgSeqIDs{}, "https://fuwastudy.example.com")

	res1, err := svc.RunDailyJob(ctx)
	if err != nil {
		t.Fatalf("first RunDailyJob: %v", err)
	}
	if res1.SentCount < 1 {
		t.Fatalf("expected at least 1 sent report in first Postgres job run: %+v", res1)
	}
	callsAfterFirst := notifier.calls

	res2, err := svc.RunDailyJob(ctx)
	if err != nil {
		t.Fatalf("second RunDailyJob: %v", err)
	}
	if res2.SkippedDuplicateCount < 1 || notifier.calls != callsAfterFirst {
		t.Fatalf("expected second Postgres job run to skip duplicate without re-notifying, got %+v calls=%d (was %d)", res2, notifier.calls, callsAfterFirst)
	}

	dupErr := store.SaveLineReport(ctx, family.LineReportRecord{
		ID:            "rep_pg_dup_direct",
		FamilyID:      famID,
		ChildID:       childID,
		Date:          "2026-12-20",
		TriggerSource: family.LineTriggerScheduled,
		RetryKey:      family.ScheduledRetryKey(famID, childID, "2026-12-20"),
		DeliveryMode:  "line",
		Status:        "sent",
		Highlights:    "dup",
		TryingNow:     "dup",
		ParentURL:     "https://fuwastudy.example.com/?parent=1",
		MessageText:   "dup",
	})
	if !errors.Is(dupErr, family.ErrDuplicateScheduledReport) {
		t.Fatalf("expected DB partial unique index to return ErrDuplicateScheduledReport, got %v", dupErr)
	}

	var count int
	if err := pool.QueryRow(ctx, `SELECT COUNT(*) FROM line_reports WHERE family_id = $1`, famID).Scan(&count); err != nil {
		t.Fatalf("count line_reports: %v", err)
	}
	if count != 1 {
		t.Fatalf("expected exactly 1 persisted line_report row, got %d", count)
	}
}
