package reward_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/reward"
)

type stubProgress struct {
	chars  map[string]bool
	crowns int
}

func (s *stubProgress) MasteredHiraganaChars(_ context.Context, _ string) (map[string]bool, error) {
	return s.chars, nil
}
func (s *stubProgress) CrownCount(_ context.Context, _ string) (int, error) {
	return s.crowns, nil
}

func TestLoginBonus7DayStreakTicket(t *testing.T) {
	ctx := context.Background()
	repo, _ := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	clk := &platform.FixedClock{Current: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	svc := reward.NewService(repo, reward.NewMemoryStore(), &stubProgress{chars: map[string]bool{}}, clk)

	for day := 1; day <= 7; day++ {
		res, err := svc.ClaimDailyLoginBonus(ctx, "c1")
		if err != nil {
			t.Fatalf("day %d claim failed: %v", day, err)
		}
		if res.AlreadyClaimed || res.StonesAwarded != reward.DailyLoginBonusStones || res.LoginStreak != day {
			t.Fatalf("day %d unexpected result: %+v", day, res)
		}
		if day < 7 && res.TicketAwarded {
			t.Fatalf("ticket must not be awarded on day %d", day)
		}
		if day == 7 && !res.TicketAwarded {
			t.Fatal("ticket must be awarded on day 7 streak")
		}
		// Same-day duplicate claim must be idempotent
		dup, _ := svc.ClaimDailyLoginBonus(ctx, "c1")
		if !dup.AlreadyClaimed || dup.StonesAwarded != 0 {
			t.Fatalf("same-day second claim must be already_claimed: %+v", dup)
		}
		clk.Advance(24 * time.Hour)
	}

	// Skip a day -> streak resets to 1
	clk.Advance(24 * time.Hour)
	resetRes, _ := svc.ClaimDailyLoginBonus(ctx, "c1")
	if resetRes.LoginStreak != 1 {
		t.Fatalf("expected streak reset to 1 after gap, got %d", resetRes.LoginStreak)
	}
}

func TestGacha10PullPityDuplicateShardsAndExchange(t *testing.T) {
	ctx := context.Background()
	repo, _ := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	clk := &platform.FixedClock{Current: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	svc := reward.NewService(repo, reward.NewMemoryStore(), &stubProgress{chars: map[string]bool{}}, clk)

	// Force non-rarity-3 rolls (roll=80 => rarity 1, pool index=0 => stk_star which is initially owned -> duplicate!)
	svc.WithRandInt(func(n int) int {
		if n == 100 {
			return 80
		}
		return 0
	})

	_, _ = svc.AddStones(ctx, "c1", 600)

	for pull := 1; pull <= 9; pull++ {
		res, err := svc.PullGacha(ctx, "c1", false)
		if err != nil {
			t.Fatalf("pull %d failed: %v", pull, err)
		}
		if res.PityTriggered || res.Item.Rarity != 1 {
			t.Fatalf("pull %d unexpected rarity/pity: %+v", pull, res)
		}
		if !res.IsDuplicate || res.ShardsAwarded != reward.DuplicateShardsRarity1 {
			t.Fatalf("pull %d expected duplicate shard rescue, got %+v", pull, res)
		}
		if res.State.PityCounter != pull {
			t.Fatalf("pull %d pity_counter = %d, want %d", pull, res.State.PityCounter, pull)
		}
	}

	// 10th pull MUST trigger pity -> Rarity 3 guaranteed & pity_counter resets to 0
	res10, err := svc.PullGacha(ctx, "c1", false)
	if err != nil {
		t.Fatalf("pull 10 failed: %v", err)
	}
	if !res10.PityTriggered || res10.Item.Rarity != 3 || res10.State.PityCounter != 0 {
		t.Fatalf("10th pull must guarantee rarity 3 and reset pity, got %+v", res10)
	}

	// Exchange accumulated shards (9 shards) for an unowned accessory (cost 5)
	stAfter, err := svc.ExchangeShardItem(ctx, "c1", "acc_tiara")
	if err != nil {
		t.Fatalf("ExchangeShardItem failed: %v", err)
	}
	if stAfter.Shards != 4 {
		t.Fatalf("expected 4 shards left after 5-shard exchange, got %d", stAfter.Shards)
	}
}

func TestSecretLetterUnlocksOnlyWhenAllRequiredCharsMastered(t *testing.T) {
	ctx := context.Background()
	repo, _ := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	clk := &platform.FixedClock{Current: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	prog := &stubProgress{chars: map[string]bool{"あ": true}}
	svc := reward.NewService(repo, reward.NewMemoryStore(), prog, clk)

	// ltr_01 requires ["あ", "い"] -> only "あ" mastered => locked & body hidden
	st1, _ := svc.GetState(ctx, "c1")
	if st1.Letters[0].Unlocked || st1.Letters[0].Body != "" {
		t.Fatalf("ltr_01 must remain locked until all required chars mastered: %+v", st1.Letters[0])
	}

	// Now master "い" => ltr_01 unlocks with body visible
	prog.chars["い"] = true
	st2, _ := svc.GetState(ctx, "c1")
	if !st2.Letters[0].Unlocked || st2.Letters[0].Body == "" {
		t.Fatalf("ltr_01 must unlock once あ and い are mastered: %+v", st2.Letters[0])
	}
}
