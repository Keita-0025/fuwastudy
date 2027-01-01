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
	t.Cleanup(pool.Close)

	store := familypostgres.NewStore(pool)
	famID := "fam_pg_test_pr7"
	childID := "child_pg_test_pr7"
	if _, err := pool.Exec(ctx, `DELETE FROM families WHERE id = $1`, famID); err != nil {
		t.Fatalf("cleanup stale family %s: %v", famID, err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM families WHERE id = $1`, famID); err != nil {
			t.Errorf("cleanup family %s: %v", famID, err)
		}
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

	retryFamID := "fam_pg_retry_pr7"
	retryChildID := "child_pg_retry_pr7"
	if _, err := pool.Exec(ctx, `DELETE FROM families WHERE id = $1`, retryFamID); err != nil {
		t.Fatalf("cleanup stale retry family %s: %v", retryFamID, err)
	}
	t.Cleanup(func() {
		if _, err := pool.Exec(context.Background(), `DELETE FROM families WHERE id = $1`, retryFamID); err != nil {
			t.Errorf("cleanup retry family %s: %v", retryFamID, err)
		}
	})
	if err := store.UpsertAccount(ctx, family.Account{
		ID:                  retryFamID,
		Email:               "pg-retry-pr7@example.com",
		PasswordHash:        "scrypt$deadbeef$deadbeef",
		ParentPINHash:       "scrypt$deadbeef$deadbeef",
		ChildID:             retryChildID,
		ChildName:           "そうた",
		Timezone:            "Asia/Tokyo",
		DayRolloverHour:     4,
		LineReportFrequency: family.LineFrequencyDaily,
		StartedAt:           now,
	}); err != nil {
		t.Fatalf("UpsertAccount retry family: %v", err)
	}
	retryKey := family.ScheduledRetryKey(retryFamID, retryChildID, "2026-12-20")
	initialRec := family.LineReportRecord{
		ID:                  "rep_pg_retry_1",
		FamilyID:            retryFamID,
		ChildID:             retryChildID,
		Date:                "2026-12-20",
		TriggerSource:       family.LineTriggerScheduled,
		RetryKey:            retryKey,
		DeliveryMode:        "line",
		Status:              "failed",
		Highlights:          "きょうは 1もん チャレンジしました！",
		BestHandwritingURL:  "/api/v1/assets/handwriting/child_pg_retry_pr7/hw1.png",
		BestHandwritingChar: "あ",
		TryingNow:           "「あ」に ちょうせんちゅう！",
		ParentURL:           "https://fuwastudy.example.com/?parent=1",
		MessageText:         "initial-payload-1",
	}
	if err := store.SaveLineReport(ctx, initialRec); err != nil {
		t.Fatalf("SaveLineReport failed attempt: %v", err)
	}
	foundRec, found, err := store.FindLatestScheduledLineReport(ctx, retryFamID, retryChildID, "2026-12-20", retryKey)
	if err != nil || !found || foundRec.ID != initialRec.ID || foundRec.MessageText != "initial-payload-1" {
		t.Fatalf("FindLatestScheduledLineReport = %+v found=%v err=%v", foundRec, found, err)
	}
	foundRec.Status = "sent"
	if err := store.SaveLineReport(ctx, foundRec); err != nil {
		t.Fatalf("SaveLineReport upsert to sent: %v", err)
	}
	history, err := store.ListLineReports(ctx, retryFamID)
	if err != nil || len(history) != 1 || history[0].Status != "sent" || history[0].MessageText != "initial-payload-1" {
		t.Fatalf("unexpected retry history after upsert: %+v err=%v", history, err)
	}
}

func TestPostgresUpdateChildNameAndFamilySync(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		return
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect postgres: %v", err)
	}
	t.Cleanup(pool.Close)

	store := familypostgres.NewStore(pool)
	famA := "fam_pg_rename_a"
	famB := "fam_pg_rename_b"
	primaryA := "child_pg_rename_a1"
	extraA := "child_pg_rename_a2"
	primaryB := "child_pg_rename_b1"

	for _, id := range []string{famA, famB} {
		if _, err := pool.Exec(ctx, `DELETE FROM families WHERE id = $1`, id); err != nil {
			t.Fatalf("cleanup stale family %s: %v", id, err)
		}
	}
	t.Cleanup(func() {
		for _, id := range []string{famA, famB} {
			if _, err := pool.Exec(context.Background(), `DELETE FROM families WHERE id = $1`, id); err != nil {
				t.Errorf("cleanup family %s: %v", id, err)
			}
		}
	})

	now := time.Date(2026, 12, 20, 11, 0, 0, 0, time.UTC)
	for _, acc := range []family.Account{
		{
			ID:              famA,
			Email:           "pg-rename-a@example.com",
			PasswordHash:    "scrypt$deadbeef$deadbeef",
			ParentPINHash:   "scrypt$deadbeef$deadbeef",
			ChildID:         primaryA,
			ChildName:       "ひまり",
			Timezone:        "Asia/Tokyo",
			DayRolloverHour: 4,
			StartedAt:       now,
		},
		{
			ID:              famB,
			Email:           "pg-rename-b@example.com",
			PasswordHash:    "scrypt$deadbeef$deadbeef",
			ParentPINHash:   "scrypt$deadbeef$deadbeef",
			ChildID:         primaryB,
			ChildName:       "ゆうと",
			Timezone:        "Asia/Tokyo",
			DayRolloverHour: 4,
			StartedAt:       now,
		},
	} {
		if err := store.UpsertAccount(ctx, acc); err != nil {
			t.Fatalf("UpsertAccount %s: %v", acc.ID, err)
		}
	}
	for _, child := range []family.ChildProfile{
		{ID: primaryA, FamilyID: famA, Name: "ひまり", ThemeID: "sky", StartedAt: now, CreatedAt: now},
		{ID: extraA, FamilyID: famA, Name: "そうた", ThemeID: "lavender", StartedAt: now.Add(time.Minute), CreatedAt: now.Add(time.Minute)},
		{ID: primaryB, FamilyID: famB, Name: "ゆうと", ThemeID: "pink", StartedAt: now, CreatedAt: now},
	} {
		if err := store.CreateChild(ctx, child); err != nil {
			t.Fatalf("CreateChild %s: %v", child.ID, err)
		}
	}

	updatedPrimary, err := store.UpdateChildName(ctx, famA, primaryA, "あかり")
	if err != nil {
		t.Fatalf("UpdateChildName primary: %v", err)
	}
	if updatedPrimary.ID != primaryA || updatedPrimary.Name != "あかり" || updatedPrimary.FamilyID != famA {
		t.Fatalf("unexpected updated primary: %+v", updatedPrimary)
	}
	accA, ok, err := store.GetAccountByID(ctx, famA)
	if err != nil || !ok || accA.ChildName != "あかり" {
		t.Fatalf("expected families.child_name synced to あかり, got %+v ok=%v err=%v", accA, ok, err)
	}

	updatedExtra, err := store.UpdateChildName(ctx, famA, extraA, "りく")
	if err != nil {
		t.Fatalf("UpdateChildName extra: %v", err)
	}
	if updatedExtra.ID != extraA || updatedExtra.Name != "りく" {
		t.Fatalf("unexpected updated extra: %+v", updatedExtra)
	}
	accA, ok, err = store.GetAccountByID(ctx, famA)
	if err != nil || !ok || accA.ChildName != "あかり" {
		t.Fatalf("renaming non-primary child must preserve families.child_name=あかり, got %q", accA.ChildName)
	}

	if _, err := store.UpdateChildName(ctx, famA, primaryB, "不正変更"); !errors.Is(err, family.ErrChildNotFound) {
		t.Fatalf("cross-family UpdateChildName = %v, want ErrChildNotFound", err)
	}
	if _, err := store.UpdateChildName(ctx, famA, "child_nonexistent", "不在"); !errors.Is(err, family.ErrChildNotFound) {
		t.Fatalf("missing child UpdateChildName = %v, want ErrChildNotFound", err)
	}

	accB, ok, err := store.GetAccountByID(ctx, famB)
	if err != nil || !ok || accB.ChildName != "ゆうと" {
		t.Fatalf("famB must remain untouched, got %+v ok=%v err=%v", accB, ok, err)
	}
	childrenA, err := store.ListChildren(ctx, famA)
	if err != nil || len(childrenA) != 2 || childrenA[0].Name != "あかり" || childrenA[1].Name != "りく" {
		t.Fatalf("expected persisted famA children [あかり, りく], got %+v err=%v", childrenA, err)
	}
	childrenB, err := store.ListChildren(ctx, famB)
	if err != nil || len(childrenB) != 1 || childrenB[0].Name != "ゆうと" {
		t.Fatalf("expected famB children untouched [ゆうと], got %+v err=%v", childrenB, err)
	}
}
