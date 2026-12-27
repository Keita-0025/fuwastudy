package reward_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/reward"
)

type fixedClock struct {
	current time.Time
}

func (c *fixedClock) Now() time.Time          { return c.current }
func (c *fixedClock) Advance(d time.Duration) { c.current = c.current.Add(d) }

type stubRandom struct{}

func (stubRandom) Intn(int) int { return 0 }

type stubProgress struct {
	chars    map[string]bool
	crowns   int
	mastered int
	revenges int
}

func (s *stubProgress) MasteredHiraganaChars(_ context.Context, _ string) (map[string]bool, error) {
	return s.chars, nil
}
func (s *stubProgress) CrownCount(_ context.Context, _ string) (int, error) {
	return s.crowns, nil
}
func (s *stubProgress) MasteredSkillCount(_ context.Context, _ string) (int, error) {
	return s.mastered, nil
}
func (s *stubProgress) RevengeSuccessCount(_ context.Context, _ string) (int, error) {
	return s.revenges, nil
}

func loadTestRepo(t *testing.T) *curriculum.Repository {
	t.Helper()
	repo, err := curriculum.LoadFromDir(filepath.Join("..", "..", "..", "..", "content"))
	if err != nil {
		t.Fatalf("load content: %v", err)
	}
	return repo
}

func TestLoginBonus7DayStreakTicket(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	svc := reward.NewService(repo, reward.NewMemoryStore(), &stubProgress{chars: map[string]bool{}}, clk, stubRandom{})

	for day := 1; day <= 14; day++ {
		res, err := svc.ClaimDailyLoginBonus(ctx, "c1")
		if err != nil {
			t.Fatalf("day %d claim failed: %v", day, err)
		}
		if res.AlreadyClaimed || res.WelcomeBack || res.LoginStreak != day || res.TotalLoginDays != day || res.MaxLoginStreak != day {
			t.Fatalf("day %d unexpected streak/total state: %+v", day, res)
		}
		if res.BaseStonesAwarded != reward.DailyLoginBonusStones {
			t.Fatalf("day %d base stones = %d, want %d", day, res.BaseStonesAwarded, reward.DailyLoginBonusStones)
		}

		isWeekly := day == 7 || day == 14
		if res.WeeklyBonusAwarded != isWeekly {
			t.Fatalf("day %d weekly_bonus_awarded = %v, want %v", day, res.WeeklyBonusAwarded, isWeekly)
		}
		if isWeekly {
			if res.WeeklyBonusStones != reward.WeeklyStreakBonusStones || !res.TicketAwarded || res.TicketsAwarded != 1 {
				t.Fatalf("day %d expected weekly bonus (+20 stones + 1 ticket), got %+v", day, res)
			}
			if res.StonesAwarded != reward.DailyLoginBonusStones+reward.WeeklyStreakBonusStones {
				t.Fatalf("day %d stones_awarded = %d, want 30", day, res.StonesAwarded)
			}
		} else if res.WeeklyBonusStones != 0 || res.TicketAwarded {
			t.Fatalf("day %d must not award weekly bonus or ticket: %+v", day, res)
		}

		dup, err := svc.ClaimDailyLoginBonus(ctx, "c1")
		if err != nil {
			t.Fatalf("day %d duplicate claim failed: %v", day, err)
		}
		if !dup.AlreadyClaimed || dup.StonesAwarded != 0 || dup.TicketAwarded || dup.WelcomeBack {
			t.Fatalf("same-day second claim must be no-op already_claimed: %+v", dup)
		}
		clk.Advance(24 * time.Hour)
	}

	clk.Advance(24 * time.Hour)
	resetRes, err := svc.ClaimDailyLoginBonus(ctx, "c1")
	if err != nil {
		t.Fatalf("welcome-back claim failed: %v", err)
	}
	if !resetRes.WelcomeBack {
		t.Fatalf("expected welcome_back=true after gap, got %+v", resetRes)
	}
	if resetRes.LoginStreak != 1 || resetRes.MaxLoginStreak != 14 || resetRes.TotalLoginDays != 15 {
		t.Fatalf("expected streak=1, max_streak=14, total=15 after gap, got %+v", resetRes)
	}
}

func TestCumulativeLoginMilestonesPersistAcrossStreakGaps(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2025, 1, 1, 9, 0, 0, 0, time.UTC)}
	svc := reward.NewService(repo, reward.NewMemoryStore(), &stubProgress{chars: map[string]bool{}}, clk, stubRandom{})

	expectedMilestones := map[int]struct {
		stones  int
		tickets int
	}{
		5:   {stones: 20, tickets: 0},
		10:  {stones: 30, tickets: 0},
		20:  {stones: 40, tickets: 0},
		30:  {stones: 50, tickets: 0},
		50:  {stones: 80, tickets: 0},
		100: {stones: 100, tickets: 1},
		200: {stones: 100, tickets: 1},
		300: {stones: 100, tickets: 1},
	}

	seenIDs := map[string]bool{}
	for totalDay := 1; totalDay <= 300; totalDay++ {
		res, err := svc.ClaimDailyLoginBonus(ctx, "c_cum")
		if err != nil {
			t.Fatalf("day %d claim failed: %v", totalDay, err)
		}
		if res.TotalLoginDays != totalDay {
			t.Fatalf("day %d total_login_days = %d, want %d", totalDay, res.TotalLoginDays, totalDay)
		}
		if totalDay > 1 && !res.WelcomeBack {
			t.Fatalf("day %d expected welcome_back=true when logging in every 2 days", totalDay)
		}
		if res.LoginStreak != 1 || res.WeeklyBonusAwarded {
			t.Fatalf("day %d expected streak=1 and no weekly bonus when logging in every 2 days: %+v", totalDay, res)
		}

		want, isMilestone := expectedMilestones[totalDay]
		if isMilestone {
			if len(res.LoginMilestonesAwarded) != 1 {
				t.Fatalf("day %d expected 1 cumulative milestone, got %+v", totalDay, res.LoginMilestonesAwarded)
			}
			m := res.LoginMilestonesAwarded[0]
			if seenIDs[m.ID] {
				t.Fatalf("milestone %s awarded twice", m.ID)
			}
			seenIDs[m.ID] = true
			if m.Target != totalDay || m.StonesAwarded != want.stones || m.TicketAwarded != want.tickets {
				t.Fatalf("day %d milestone mismatch: got %+v, want stones=%d tickets=%d", totalDay, m, want.stones, want.tickets)
			}
			if res.StonesAwarded != reward.DailyLoginBonusStones+want.stones || res.TicketsAwarded != want.tickets {
				t.Fatalf("day %d total award mismatch: %+v", totalDay, res)
			}
		} else if len(res.LoginMilestonesAwarded) != 0 {
			t.Fatalf("day %d unexpected cumulative milestone: %+v", totalDay, res.LoginMilestonesAwarded)
		}

		dup, err := svc.ClaimDailyLoginBonus(ctx, "c_cum")
		if err != nil || !dup.AlreadyClaimed || len(dup.LoginMilestonesAwarded) != 0 {
			t.Fatalf("day %d duplicate claim must not re-award milestone: %+v err=%v", totalDay, dup, err)
		}

		clk.Advance(48 * time.Hour)
	}

	if len(seenIDs) != len(expectedMilestones) {
		t.Fatalf("claimed milestones = %d, want %d", len(seenIDs), len(expectedMilestones))
	}
	st, err := svc.GetState(ctx, "c_cum")
	if err != nil {
		t.Fatalf("get state failed: %v", err)
	}
	if st.TotalLoginDays != 300 || len(st.ClaimedLoginMilestones) != len(expectedMilestones) {
		t.Fatalf("final state mismatch: total=%d claimed=%d", st.TotalLoginDays, len(st.ClaimedLoginMilestones))
	}
}

func TestLearningMilestonesAwardedOnceAcrossAllCategories(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	prog := &stubProgress{chars: map[string]bool{}}
	svc := reward.NewService(repo, reward.NewMemoryStore(), prog, clk, stubRandom{})

	none, err := svc.EvaluateLearningMilestones(ctx, "c_learn")
	if err != nil || len(none.Awards) != 0 || none.StonesAwarded != 0 {
		t.Fatalf("expected 0 awards at 0 progress, got %+v err=%v", none, err)
	}

	prog.mastered = 4
	prog.crowns = 1
	prog.revenges = 1
	res1, err := svc.EvaluateLearningMilestones(ctx, "c_learn")
	if err != nil {
		t.Fatalf("eval 1 failed: %v", err)
	}
	if len(res1.Awards) != 2 || res1.StonesAwarded != 40 {
		t.Fatalf("expected crown_1 + revenge_1 (40 stones), got %+v", res1)
	}

	resDup, err := svc.EvaluateLearningMilestones(ctx, "c_learn")
	if err != nil || len(resDup.Awards) != 0 || resDup.StonesAwarded != 0 {
		t.Fatalf("re-evaluation with unchanged progress must award nothing, got %+v err=%v", resDup, err)
	}

	prog.mastered = 99
	prog.crowns = 50
	prog.revenges = 20
	resAll, err := svc.EvaluateLearningMilestones(ctx, "c_learn")
	if err != nil {
		t.Fatalf("eval all failed: %v", err)
	}
	if len(resAll.Awards) != 13 {
		t.Fatalf("expected remaining 13 learning milestones, got %d (%+v)", len(resAll.Awards), resAll.Awards)
	}

	resAfterAll, err := svc.EvaluateLearningMilestones(ctx, "c_learn")
	if err != nil || len(resAfterAll.Awards) != 0 || resAfterAll.StonesAwarded != 0 {
		t.Fatalf("after all milestones claimed, re-eval must award nothing: %+v err=%v", resAfterAll, err)
	}

	st, err := svc.GetState(ctx, "c_learn")
	if err != nil {
		t.Fatalf("get state failed: %v", err)
	}
	if len(st.ClaimedLearningMilestones) != 15 || len(st.LearningMilestones) != 15 {
		t.Fatalf("expected 15 claimed/total learning milestones, got claimed=%d views=%d",
			len(st.ClaimedLearningMilestones), len(st.LearningMilestones))
	}
}

func TestDailyPracticeStoneCapAndNextLearningDayReset(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)}
	svc := reward.NewService(repo, reward.NewMemoryStore(), &stubProgress{chars: map[string]bool{}}, clk, stubRandom{})

	for i := 1; i <= 3; i++ {
		res, err := svc.AddPracticeStonesForDay(ctx, "c_cap", "2026-12-10", 5)
		if err != nil {
			t.Fatalf("practice %d failed: %v", i, err)
		}
		if res.Awarded != 5 || res.DailyEarned != i*5 || res.DailyLimit != reward.DailyPracticeStoneLimit {
			t.Fatalf("practice %d unexpected result: %+v", i, res)
		}
		if res.CapReached != (i == 3) {
			t.Fatalf("practice %d cap_reached = %v, want %v", i, res.CapReached, i == 3)
		}
	}

	capped, err := svc.AddPracticeStonesForDay(ctx, "c_cap", "2026-12-10", 5)
	if err != nil {
		t.Fatalf("4th practice failed: %v", err)
	}
	if capped.Awarded != 0 || !capped.CapReached || capped.DailyEarned != 15 || capped.WalletStones != 75 {
		t.Fatalf("4th practice must award 0 stones at daily cap 15: %+v", capped)
	}

	uncappedStones, err := svc.AddStones(ctx, "c_cap", 50)
	if err != nil || uncappedStones != 125 {
		t.Fatalf("non-practice stones must remain uncapped: got %d err=%v", uncappedStones, err)
	}

	nextDay, err := svc.AddPracticeStonesForDay(ctx, "c_cap", "2026-12-11", 5)
	if err != nil {
		t.Fatalf("next day practice failed: %v", err)
	}
	if nextDay.Awarded != 5 || nextDay.DailyEarned != 5 || nextDay.CapReached || nextDay.WalletStones != 130 {
		t.Fatalf("next learning day must reset daily practice cap: %+v", nextDay)
	}
}

func TestGacha10PullPityDuplicateShardsAndExchange(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	svc := reward.NewService(repo, reward.NewMemoryStore(), &stubProgress{chars: map[string]bool{}}, clk, stubRandom{})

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

	res10, err := svc.PullGacha(ctx, "c1", false)
	if err != nil {
		t.Fatalf("pull 10 failed: %v", err)
	}
	if !res10.PityTriggered || res10.Item.Rarity != 3 || res10.IsDuplicate || res10.State.PityCounter != 0 {
		t.Fatalf("10th pull must guarantee unowned rarity 3 and reset pity, got %+v", res10)
	}

	stAfter, err := svc.ExchangeShardItem(ctx, "c1", "acc_tiara")
	if err != nil {
		t.Fatalf("ExchangeShardItem failed: %v", err)
	}
	if stAfter.Shards != 4 {
		t.Fatalf("expected 4 shards left after 5-shard exchange, got %d", stAfter.Shards)
	}
}

func TestGachaEarlySSRResetsPityUnownedSSRPriorityAllOwnedRescueAndTicketExchange(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	svc := reward.NewService(repo, reward.NewMemoryStore(), &stubProgress{chars: map[string]bool{}}, clk, stubRandom{})
	_, _ = svc.AddStones(ctx, "c_gacha", 5000)

	rollVal := 80
	svc.WithRandInt(func(n int) int {
		if n == 100 {
			return rollVal
		}
		return 0
	})

	for i := 1; i <= 4; i++ {
		res, err := svc.PullGacha(ctx, "c_gacha", false)
		if err != nil || res.State.PityCounter != i {
			t.Fatalf("pull %d expected pity=%d, got %+v err=%v", i, i, res, err)
		}
	}

	rollVal = 5
	earlySSR, err := svc.PullGacha(ctx, "c_gacha", false)
	if err != nil {
		t.Fatalf("early SSR pull failed: %v", err)
	}
	if earlySSR.PityTriggered || earlySSR.Item.Rarity != 3 || earlySSR.State.PityCounter != 0 {
		t.Fatalf("early SSR must reset pity counter to 0 without pity flag, got %+v", earlySSR)
	}

	rollVal = 80
	ssrOwned := map[string]bool{earlySSR.Item.ID: true}
	for round := 0; round < 3; round++ {
		for p := 1; p <= 9; p++ {
			if _, err := svc.PullGacha(ctx, "c_gacha", false); err != nil {
				t.Fatalf("round %d pull %d failed: %v", round, p, err)
			}
		}
		pityRes, err := svc.PullGacha(ctx, "c_gacha", false)
		if err != nil {
			t.Fatalf("round %d pity pull failed: %v", round, err)
		}
		if !pityRes.PityTriggered || pityRes.Item.Rarity != 3 || pityRes.IsDuplicate || ssrOwned[pityRes.Item.ID] {
			t.Fatalf("round %d pity must prioritize unowned SSR, got %+v", round, pityRes)
		}
		ssrOwned[pityRes.Item.ID] = true
	}

	for p := 1; p <= 9; p++ {
		if _, err := svc.PullGacha(ctx, "c_gacha", false); err != nil {
			t.Fatalf("all-owned setup pull %d failed: %v", p, err)
		}
	}
	dupPity, err := svc.PullGacha(ctx, "c_gacha", false)
	if err != nil {
		t.Fatalf("all-owned pity pull failed: %v", err)
	}
	if !dupPity.PityTriggered || dupPity.Item.Rarity != 3 || !dupPity.IsDuplicate || dupPity.ShardsAwarded != reward.DuplicateShardsRarity3 {
		t.Fatalf("when all SSRs owned, pity must award duplicate SSR shard rescue (+5), got %+v", dupPity)
	}

	shardsBefore := dupPity.State.Shards
	ticketsBefore := dupPity.State.GachaTickets
	if shardsBefore < reward.ShardExchangeTicketCost {
		t.Fatalf("expected at least %d shards for ticket exchange, got %d", reward.ShardExchangeTicketCost, shardsBefore)
	}
	afterTicket, err := svc.ExchangeShardsForTicket(ctx, "c_gacha")
	if err != nil {
		t.Fatalf("ExchangeShardsForTicket failed: %v", err)
	}
	if afterTicket.Shards != shardsBefore-reward.ShardExchangeTicketCost || afterTicket.GachaTickets != ticketsBefore+1 {
		t.Fatalf("ticket exchange mismatch: shards %d->%d, tickets %d->%d",
			shardsBefore, afterTicket.Shards, ticketsBefore, afterTicket.GachaTickets)
	}
}

func TestSecretLetterUnlocksOnlyWhenAllRequiredCharsMastered(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 1, 8, 0, 0, 0, time.UTC)}
	prog := &stubProgress{chars: map[string]bool{"あ": true}}
	svc := reward.NewService(repo, reward.NewMemoryStore(), prog, clk, stubRandom{})

	st1, _ := svc.GetState(ctx, "c1")
	if st1.Letters[0].Unlocked || st1.Letters[0].Body != "" {
		t.Fatalf("ltr_01 must remain locked until all required chars mastered: %+v", st1.Letters[0])
	}

	prog.chars["い"] = true
	st2, _ := svc.GetState(ctx, "c1")
	if !st2.Letters[0].Unlocked || st2.Letters[0].Body == "" {
		t.Fatalf("ltr_01 must unlock once あ and い are mastered: %+v", st2.Letters[0])
	}
}

func TestLegacyWalletNormalizationAndBackwardDayCapGuard(t *testing.T) {
	ctx := context.Background()
	repo := loadTestRepo(t)
	clk := &fixedClock{current: time.Date(2026, 12, 27, 9, 0, 0, 0, time.UTC)}
	store := reward.NewMemoryStore()
	if err := store.SaveWallet(ctx, reward.WalletRecord{
		ChildID:       "c_legacy",
		Stones:        100,
		LoginStreak:   6,
		LastLoginDate: "2026-12-26",
		ThemeID:       "sky",
	}); err != nil {
		t.Fatalf("seed legacy wallet: %v", err)
	}

	svc := reward.NewService(repo, store, &stubProgress{chars: map[string]bool{}}, clk, stubRandom{})
	before, err := svc.GetStateForDay(ctx, "c_legacy", "2026-12-27")
	if err != nil {
		t.Fatalf("get state failed: %v", err)
	}
	if before.TotalLoginDays != 6 || before.MaxLoginStreak != 6 {
		t.Fatalf("legacy wallet must backfill total_login_days=6 and max_login_streak=6, got total=%d max=%d",
			before.TotalLoginDays, before.MaxLoginStreak)
	}

	res, err := svc.ClaimDailyLoginBonusForDay(ctx, "c_legacy", "2026-12-27")
	if err != nil {
		t.Fatalf("claim next day failed: %v", err)
	}
	if res.LoginStreak != 7 || res.TotalLoginDays != 7 || res.MaxLoginStreak != 7 || !res.WeeklyBonusAwarded || len(res.LoginMilestonesAwarded) != 1 {
		t.Fatalf("expected streak=7, total=7, weekly bonus + 5-day milestone, got %+v", res)
	}

	pastState, err := svc.GetStateForDay(ctx, "c_legacy", "2026-12-26")
	if err != nil {
		t.Fatalf("get past day state failed: %v", err)
	}
	if !pastState.ClaimedToday {
		t.Fatal("ClaimedToday must stay true when query day precedes LastLoginDate")
	}

	if _, err := svc.AddPracticeStonesForDay(ctx, "c_legacy", "2026-12-27", 15); err != nil {
		t.Fatalf("fill daily practice cap: %v", err)
	}
	backward, err := svc.AddPracticeStonesForDay(ctx, "c_legacy", "2026-12-26", 5)
	if err != nil {
		t.Fatalf("backward day practice failed: %v", err)
	}
	if backward.Awarded != 0 || !backward.CapReached || backward.DailyEarned != 15 {
		t.Fatalf("backward learning day must not reset daily practice cap: %+v", backward)
	}
}
