package reward

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/character"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

var jstLoc = time.FixedZone("Asia/Tokyo", 9*60*60)

type Clock interface {
	Now() time.Time
}

type Randomizer interface {
	Intn(n int) int
}

type ProgressReader interface {
	MasteredHiraganaChars(ctx context.Context, childID string) (map[string]bool, error)
	CrownCount(ctx context.Context, childID string) (int, error)
	MasteredSkillCount(ctx context.Context, childID string) (int, error)
	RevengeSuccessCount(ctx context.Context, childID string) (int, error)
}

type Service struct {
	mu       sync.Mutex
	repo     *curriculum.Repository
	store    Store
	progress ProgressReader
	clock    Clock
	randInt  func(n int) int
}

func NewService(repo *curriculum.Repository, store Store, progress ProgressReader, clock Clock, rng Randomizer) *Service {
	return &Service{
		repo:     repo,
		store:    store,
		progress: progress,
		clock:    clock,
		randInt:  rng.Intn,
	}
}

func (s *Service) WithRandInt(fn func(n int) int) *Service {
	s.randInt = fn
	return s
}

func (s *Service) ensureWallet(ctx context.Context, childID string) (WalletRecord, error) {
	w, ok, err := s.store.GetWallet(ctx, childID)
	if err != nil {
		return WalletRecord{}, err
	}
	if ok {
		if w.ThemeID == "" {
			w.ThemeID = "sky"
		}
		if w.LoginStreak > w.MaxLoginStreak {
			w.MaxLoginStreak = w.LoginStreak
		}
		if w.MaxLoginStreak > w.TotalLoginDays {
			w.TotalLoginDays = w.MaxLoginStreak
		}
		if w.TotalLoginDays == 0 && w.LastLoginDate != "" {
			w.TotalLoginDays = 1
		}
		return cloneWallet(w), nil
	}
	w = WalletRecord{
		ChildID:                   childID,
		Stones:                    60,
		Shards:                    0,
		GachaTickets:              0,
		PityCounter:               0,
		LoginStreak:               0,
		TotalLoginDays:            0,
		MaxLoginStreak:            0,
		ClaimedLoginMilestones:    []string{},
		ClaimedLearningMilestones: []string{},
		ThemeID:                   "sky",
		EquippedAccessories:       []string{"acc_ribbon"},
		RoomFurniture:             []string{"fur_plush"},
		OwnedItemIDs:              []string{"stk_star", "stk_ribbon", "acc_ribbon", "fur_plush"},
		StickerPlacements: []StickerPlacement{
			{ID: "place_1", ItemID: "stk_star", X: 0.24, Y: 0.32, Scale: 1.0, Rotation: -8},
			{ID: "place_2", ItemID: "stk_ribbon", X: 0.68, Y: 0.45, Scale: 1.1, Rotation: 10},
		},
		ReadLetterIDs: []string{},
	}
	if err := s.store.SaveWallet(ctx, w); err != nil {
		return WalletRecord{}, err
	}
	existingTickets, err := s.store.ListRealTickets(ctx, childID)
	if err == nil && len(existingTickets) == 0 {
		_ = s.store.SaveRealTickets(ctx, childID, []RealRewardTicket{
			{ID: "rt_icecream", Title: "すきな アイスを えらべる けん", RequiredCrowns: 5},
			{ID: "rt_park", Title: "おおきな こうえんに いく けん", RequiredCrowns: 10},
		})
	}
	return w, nil
}

func (s *Service) AddStones(ctx context.Context, childID string, amount int) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return 0, err
	}
	if amount <= 0 {
		return w.Stones, nil
	}
	w.Stones += amount
	if err := s.store.SaveWallet(ctx, w); err != nil {
		return 0, err
	}
	return w.Stones, nil
}

func applyPracticeStonesToWallet(w *WalletRecord, day string, amount int) (int, bool) {
	dateAdvanced := w.DailyPracticeStonesDate == "" || w.DailyPracticeStonesDate < day
	if dateAdvanced {
		w.DailyPracticeStonesDate = day
		w.DailyPracticeStonesEarned = 0
	}
	awarded := 0
	if amount > 0 {
		remaining := max(0, DailyPracticeStoneLimit-w.DailyPracticeStonesEarned)
		awarded = min(amount, remaining)
		w.Stones += awarded
		w.DailyPracticeStonesEarned += awarded
	}
	return awarded, awarded > 0 || (dateAdvanced && amount > 0)
}

func (s *Service) AddPracticeStonesForDay(ctx context.Context, childID, learningDay string, amount int) (PracticeStoneAwardResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return PracticeStoneAwardResult{}, err
	}
	day := s.resolveDay(learningDay)
	awarded, dirty := applyPracticeStonesToWallet(&w, day, amount)
	if dirty {
		if err := s.store.SaveWallet(ctx, w); err != nil {
			return PracticeStoneAwardResult{}, err
		}
	}
	return PracticeStoneAwardResult{
		Awarded:      awarded,
		WalletStones: w.Stones,
		DailyEarned:  w.DailyPracticeStonesEarned,
		DailyLimit:   DailyPracticeStoneLimit,
		CapReached:   w.DailyPracticeStonesEarned >= DailyPracticeStoneLimit,
	}, nil
}

func (s *Service) ApplyAttemptRewardsForDay(ctx context.Context, childID, learningDay string, items []AttemptRewardItem) (AttemptRewardsBatchResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return AttemptRewardsBatchResult{}, err
	}
	day := s.resolveDay(learningDay)
	adjusted := make([]int, len(items))
	totalAwarded := 0
	practiceCapped := false
	dirty := false

	for i, item := range items {
		if item.Stones <= 0 {
			continue
		}
		if item.PracticeCapped {
			granted, changed := applyPracticeStonesToWallet(&w, day, item.Stones)
			adjusted[i] = granted
			totalAwarded += granted
			dirty = dirty || changed
			if granted < item.Stones {
				practiceCapped = true
			}
			continue
		}
		w.Stones += item.Stones
		adjusted[i] = item.Stones
		totalAwarded += item.Stones
		dirty = true
	}

	counts, err := s.readLearningCounts(ctx, childID)
	if err != nil {
		return AttemptRewardsBatchResult{}, err
	}
	awards, milestoneStones := claimEligibleLearningMilestones(&w, counts)
	if len(awards) > 0 {
		w.Stones += milestoneStones
		totalAwarded += milestoneStones
		dirty = true
	}
	if dirty {
		if err := s.store.SaveWallet(ctx, w); err != nil {
			return AttemptRewardsBatchResult{}, err
		}
	}

	dailyEarned := 0
	if w.DailyPracticeStonesDate != "" && w.DailyPracticeStonesDate >= day {
		dailyEarned = w.DailyPracticeStonesEarned
	}
	return AttemptRewardsBatchResult{
		AdjustedStones:            adjusted,
		TotalStonesAwarded:        totalAwarded,
		PracticeStonesCapped:      practiceCapped,
		DailyPracticeStonesEarned: dailyEarned,
		DailyPracticeStonesLimit:  DailyPracticeStoneLimit,
		MilestoneAwards:           awards,
		WalletStones:              w.Stones,
	}, nil
}

func (s *Service) EvaluateLearningMilestones(ctx context.Context, childID string) (LearningMilestoneEvalResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return LearningMilestoneEvalResult{}, err
	}
	counts, err := s.readLearningCounts(ctx, childID)
	if err != nil {
		return LearningMilestoneEvalResult{}, err
	}
	awards, stones := claimEligibleLearningMilestones(&w, counts)
	if len(awards) > 0 {
		w.Stones += stones
		if err := s.store.SaveWallet(ctx, w); err != nil {
			return LearningMilestoneEvalResult{}, err
		}
	}
	return LearningMilestoneEvalResult{
		Awards:        awards,
		StonesAwarded: stones,
		WalletStones:  w.Stones,
	}, nil
}

func (s *Service) defaultToday() string {
	return s.clock.Now().In(jstLoc).Format("2006-01-02")
}

func (s *Service) GetState(ctx context.Context, childID string) (RewardState, error) {
	return s.GetStateForDay(ctx, childID, s.defaultToday())
}

func (s *Service) GetStateForDay(ctx context.Context, childID, learningDay string) (RewardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return RewardState{}, err
	}
	return s.buildState(ctx, w, s.resolveDay(learningDay))
}

func (s *Service) ClaimDailyLoginBonus(ctx context.Context, childID string) (LoginBonusResult, error) {
	return s.ClaimDailyLoginBonusForDay(ctx, childID, s.defaultToday())
}

func (s *Service) ClaimDailyLoginBonusForDay(ctx context.Context, childID, learningDay string) (LoginBonusResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return LoginBonusResult{}, err
	}
	today := s.resolveDay(learningDay)
	if w.LastLoginDate != "" && w.LastLoginDate >= today {
		st, err := s.buildState(ctx, w, today)
		return LoginBonusResult{
			AlreadyClaimed:         true,
			LoginStreak:            w.LoginStreak,
			TotalLoginDays:         w.TotalLoginDays,
			MaxLoginStreak:         w.MaxLoginStreak,
			LoginMilestonesAwarded: []MilestoneAward{},
			State:                  st,
		}, err
	}

	yesterday, err := previousDayKey(today)
	if err != nil {
		return LoginBonusResult{}, err
	}
	welcomeBack := false
	switch {
	case w.LastLoginDate == yesterday:
		w.LoginStreak++
	case w.LastLoginDate != "":
		w.LoginStreak = 1
		welcomeBack = true
	default:
		w.LoginStreak = 1
	}
	w.TotalLoginDays++
	if w.LoginStreak > w.MaxLoginStreak {
		w.MaxLoginStreak = w.LoginStreak
	}
	w.LastLoginDate = today

	baseStones := DailyLoginBonusStones
	weeklyBonusStones := 0
	weeklyBonusAwarded := false
	ticketsAwarded := 0
	if w.LoginStreak%StreakTicketThreshold == 0 {
		weeklyBonusStones = WeeklyStreakBonusStones
		weeklyBonusAwarded = true
		ticketsAwarded++
	}

	loginAwards, milestoneStones, milestoneTickets := claimEligibleLoginMilestones(&w)
	totalStones := baseStones + weeklyBonusStones + milestoneStones
	ticketsAwarded += milestoneTickets
	w.Stones += totalStones
	w.GachaTickets += ticketsAwarded

	if err := s.store.SaveWallet(ctx, w); err != nil {
		return LoginBonusResult{}, err
	}
	st, err := s.buildState(ctx, w, today)
	return LoginBonusResult{
		AlreadyClaimed:         false,
		WelcomeBack:            welcomeBack,
		StonesAwarded:          totalStones,
		BaseStonesAwarded:      baseStones,
		WeeklyBonusStones:      weeklyBonusStones,
		WeeklyBonusAwarded:     weeklyBonusAwarded,
		TicketAwarded:          ticketsAwarded > 0,
		TicketsAwarded:         ticketsAwarded,
		LoginStreak:            w.LoginStreak,
		TotalLoginDays:         w.TotalLoginDays,
		MaxLoginStreak:         w.MaxLoginStreak,
		LoginMilestonesAwarded: loginAwards,
		State:                  st,
	}, err
}

func (s *Service) PullGacha(ctx context.Context, childID string, useTicket bool) (GachaPullResult, error) {
	return s.PullGachaForDay(ctx, childID, useTicket, s.defaultToday())
}

func (s *Service) PullGachaForDay(ctx context.Context, childID string, useTicket bool, learningDay string) (GachaPullResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return GachaPullResult{}, err
	}
	if err := consumeGachaCost(&w, useTicket); err != nil {
		return GachaPullResult{}, err
	}

	targetRarity, pityTriggered := s.rollGachaRarity(w.PityCounter)
	pool := s.itemsByRarity(targetRarity)
	if len(pool) == 0 {
		return GachaPullResult{}, fmt.Errorf("no gacha items for rarity %d", targetRarity)
	}
	if pityTriggered {
		if unowned := filterUnownedItems(pool, w.OwnedItemIDs); len(unowned) > 0 {
			pool = unowned
		}
	}
	picked := pool[s.randInt(len(pool))]

	if picked.Rarity == 3 {
		w.PityCounter = 0
	} else {
		w.PityCounter++
	}

	isDuplicate, shardsAwarded := applyGachaOwnership(&w, picked)
	if err := s.store.SaveWallet(ctx, w); err != nil {
		return GachaPullResult{}, err
	}
	st, err := s.buildState(ctx, w, s.resolveDay(learningDay))
	return GachaPullResult{
		Item:          picked,
		IsDuplicate:   isDuplicate,
		ShardsAwarded: shardsAwarded,
		PityTriggered: pityTriggered,
		State:         st,
	}, err
}

func consumeGachaCost(w *WalletRecord, useTicket bool) error {
	if useTicket {
		if w.GachaTickets <= 0 {
			return errors.New("ガチャチケットがありません")
		}
		w.GachaTickets--
		return nil
	}
	if w.Stones < GachaCostStones {
		return errors.New("ほしのしずくが たりません")
	}
	w.Stones -= GachaCostStones
	return nil
}

func (s *Service) rollGachaRarity(pityCounter int) (int, bool) {
	if pityCounter+1 >= GachaPityThreshold {
		return 3, true
	}
	roll := s.randInt(100)
	switch {
	case roll < 10:
		return 3, false
	case roll < 40:
		return 2, false
	default:
		return 1, false
	}
}

func applyGachaOwnership(w *WalletRecord, picked curriculum.GachaItem) (bool, int) {
	if !slices.Contains(w.OwnedItemIDs, picked.ID) {
		w.OwnedItemIDs = append(w.OwnedItemIDs, picked.ID)
		return false, 0
	}
	shards := DuplicateShardsRarity1
	switch picked.Rarity {
	case 3:
		shards = DuplicateShardsRarity3
	case 2:
		shards = DuplicateShardsRarity2
	}
	w.Shards += shards
	return true, shards
}

func (s *Service) ExchangeShardItem(ctx context.Context, childID, itemID string) (RewardState, error) {
	return s.ExchangeShardItemForDay(ctx, childID, itemID, s.defaultToday())
}

func (s *Service) ExchangeShardsForTicket(ctx context.Context, childID string) (RewardState, error) {
	return s.ExchangeShardsForTicketForDay(ctx, childID, s.defaultToday())
}

func (s *Service) ExchangeShardsForTicketForDay(ctx context.Context, childID, learningDay string) (RewardState, error) {
	return s.ExchangeShardItemForDay(ctx, childID, ShardExchangeTicketID, learningDay)
}

func (s *Service) ExchangeShardItemForDay(ctx context.Context, childID, itemID, learningDay string) (RewardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return RewardState{}, err
	}
	if itemID == ShardExchangeTicketID {
		if w.Shards < ShardExchangeTicketCost {
			return RewardState{}, errors.New("ほしのかけらが足りません")
		}
		w.Shards -= ShardExchangeTicketCost
		w.GachaTickets++
		if err := s.store.SaveWallet(ctx, w); err != nil {
			return RewardState{}, err
		}
		return s.buildState(ctx, w, s.resolveDay(learningDay))
	}
	target, ok := s.findCatalogItem(itemID)
	if !ok {
		return RewardState{}, errors.New("アイテムが見つかりません")
	}
	if slices.Contains(w.OwnedItemIDs, target.ID) {
		return RewardState{}, errors.New("すでに持っているアイテムです")
	}
	if w.Shards < target.ShardCost {
		return RewardState{}, errors.New("ほしのかけらが足りません")
	}
	w.Shards -= target.ShardCost
	w.OwnedItemIDs = append(w.OwnedItemIDs, target.ID)
	if err := s.store.SaveWallet(ctx, w); err != nil {
		return RewardState{}, err
	}
	return s.buildState(ctx, w, s.resolveDay(learningDay))
}

func (s *Service) UpdateProfile(ctx context.Context, childID string, upd ProfileUpdate) (RewardState, error) {
	return s.UpdateProfileForDay(ctx, childID, upd, s.defaultToday())
}

func (s *Service) UpdateProfileForDay(ctx context.Context, childID string, upd ProfileUpdate, learningDay string) (RewardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return RewardState{}, err
	}
	if upd.ThemeID != "" {
		if !character.IsValidTheme(upd.ThemeID) {
			return RewardState{}, errors.New("invalid theme_id")
		}
		w.ThemeID = upd.ThemeID
	}
	if upd.EquippedAccessories != nil {
		w.EquippedAccessories = s.filterOwnedByCategory(w.OwnedItemIDs, upd.EquippedAccessories, "accessory")
	}
	if upd.RoomFurniture != nil {
		w.RoomFurniture = s.filterOwnedByCategory(w.OwnedItemIDs, upd.RoomFurniture, "furniture", "mascot_theme")
	}
	if err := s.store.SaveWallet(ctx, w); err != nil {
		return RewardState{}, err
	}
	return s.buildState(ctx, w, s.resolveDay(learningDay))
}

func (s *Service) filterOwnedByCategory(owned, requested []string, allowedCategories ...string) []string {
	valid := make([]string, 0, len(requested))
	seen := map[string]bool{}
	for _, id := range requested {
		if seen[id] || !slices.Contains(owned, id) {
			continue
		}
		if item, ok := s.findCatalogItem(id); ok && slices.Contains(allowedCategories, item.Category) {
			valid = append(valid, id)
			seen[id] = true
		}
	}
	return valid
}

func (s *Service) SaveStickerPlacements(ctx context.Context, childID string, placements []StickerPlacement) (RewardState, error) {
	return s.SaveStickerPlacementsForDay(ctx, childID, placements, s.defaultToday())
}

func (s *Service) SaveStickerPlacementsForDay(ctx context.Context, childID string, placements []StickerPlacement, learningDay string) (RewardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return RewardState{}, err
	}
	cleaned := make([]StickerPlacement, 0, len(placements))
	for _, p := range placements {
		if !slices.Contains(w.OwnedItemIDs, p.ItemID) {
			continue
		}
		item, ok := s.findCatalogItem(p.ItemID)
		if !ok || item.Category != "sticker" {
			continue
		}
		p.X = clamp01(p.X)
		p.Y = clamp01(p.Y)
		if p.Scale <= 0 {
			p.Scale = 1.0
		}
		cleaned = append(cleaned, p)
	}
	w.StickerPlacements = cleaned
	if err := s.store.SaveWallet(ctx, w); err != nil {
		return RewardState{}, err
	}
	return s.buildState(ctx, w, s.resolveDay(learningDay))
}

func (s *Service) MarkLetterRead(ctx context.Context, childID, letterID string) (RewardState, error) {
	return s.MarkLetterReadForDay(ctx, childID, letterID, s.defaultToday())
}

func (s *Service) MarkLetterReadForDay(ctx context.Context, childID, letterID, learningDay string) (RewardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return RewardState{}, err
	}
	chars, err := s.progress.MasteredHiraganaChars(ctx, childID)
	if err != nil {
		return RewardState{}, err
	}
	unlocked := false
	for _, l := range s.repo.Letters() {
		if l.ID == letterID && isLetterUnlocked(l, chars) {
			unlocked = true
			break
		}
	}
	if !unlocked {
		return RewardState{}, errors.New("この手紙はまだ解禁されていません")
	}
	if !slices.Contains(w.ReadLetterIDs, letterID) {
		w.ReadLetterIDs = append(w.ReadLetterIDs, letterID)
		if err := s.store.SaveWallet(ctx, w); err != nil {
			return RewardState{}, err
		}
	}
	return s.buildState(ctx, w, s.resolveDay(learningDay))
}

func (s *Service) UnlockedLetterIDs(ctx context.Context, childID string) ([]string, error) {
	chars, err := s.progress.MasteredHiraganaChars(ctx, childID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0)
	for _, l := range s.repo.Letters() {
		if isLetterUnlocked(l, chars) {
			ids = append(ids, l.ID)
		}
	}
	return ids, nil
}

func (s *Service) SaveRealTickets(ctx context.Context, childID string, tickets []RealRewardTicket) ([]RealRewardTicket, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if tickets == nil {
		tickets = []RealRewardTicket{}
	}
	if err := s.store.SaveRealTickets(ctx, childID, tickets); err != nil {
		return nil, err
	}
	crowns, _ := s.progress.CrownCount(ctx, childID)
	out := make([]RealRewardTicket, len(tickets))
	copy(out, tickets)
	for i := range out {
		out[i].CurrentCrowns = crowns
	}
	return out, nil
}

func (s *Service) readLearningCounts(ctx context.Context, childID string) (learningCounts, error) {
	crowns, err := s.progress.CrownCount(ctx, childID)
	if err != nil {
		return learningCounts{}, err
	}
	mastered, err := s.progress.MasteredSkillCount(ctx, childID)
	if err != nil {
		return learningCounts{}, err
	}
	revenges, err := s.progress.RevengeSuccessCount(ctx, childID)
	if err != nil {
		return learningCounts{}, err
	}
	return learningCounts{
		masteredSkills:   mastered,
		crownTests:       crowns,
		revengeSuccesses: revenges,
	}, nil
}

func (s *Service) buildState(ctx context.Context, w WalletRecord, today string) (RewardState, error) {
	chars, err := s.progress.MasteredHiraganaChars(ctx, w.ChildID)
	if err != nil {
		return RewardState{}, err
	}
	counts, err := s.readLearningCounts(ctx, w.ChildID)
	if err != nil {
		return RewardState{}, err
	}
	tickets, err := s.store.ListRealTickets(ctx, w.ChildID)
	if err != nil {
		return RewardState{}, err
	}
	if tickets == nil {
		tickets = []RealRewardTicket{}
	}
	for i := range tickets {
		tickets[i].CurrentCrowns = counts.crownTests
	}

	letters := make([]SecretLetterView, 0, len(s.repo.Letters()))
	for _, l := range s.repo.Letters() {
		unlocked := isLetterUnlocked(l, chars)
		body := ""
		if unlocked {
			body = l.Body
		}
		letters = append(letters, SecretLetterView{
			ID:            l.ID,
			SenderType:    l.SenderType,
			SenderName:    l.SenderName,
			Title:         l.Title,
			Body:          body,
			RareEnvelope:  l.RareEnvelope,
			Unlocked:      unlocked,
			Read:          slices.Contains(w.ReadLetterIDs, l.ID),
			RequiredChars: l.RequiredChars,
		})
	}

	placements := w.StickerPlacements
	if placements == nil {
		placements = []StickerPlacement{}
	}
	dailyPracticeEarned := 0
	if w.DailyPracticeStonesDate != "" && w.DailyPracticeStonesDate >= today {
		dailyPracticeEarned = w.DailyPracticeStonesEarned
	}
	return RewardState{
		Stones:                    w.Stones,
		Shards:                    w.Shards,
		GachaTickets:              w.GachaTickets,
		PityCounter:               w.PityCounter,
		LoginStreak:               w.LoginStreak,
		TotalLoginDays:            w.TotalLoginDays,
		MaxLoginStreak:            w.MaxLoginStreak,
		ClaimedToday:              w.LastLoginDate != "" && w.LastLoginDate >= today,
		ClaimedLoginMilestones:    nonNilStrings(w.ClaimedLoginMilestones),
		ClaimedLearningMilestones: nonNilStrings(w.ClaimedLearningMilestones),
		LearningMilestones:        buildLearningMilestoneViews(w.ClaimedLearningMilestones, counts),
		DailyPracticeStonesEarned: dailyPracticeEarned,
		DailyPracticeStonesLimit:  DailyPracticeStoneLimit,
		ThemeID:                   w.ThemeID,
		EquippedAccessories:       nonNilStrings(w.EquippedAccessories),
		RoomFurniture:             nonNilStrings(w.RoomFurniture),
		OwnedItemIDs:              nonNilStrings(w.OwnedItemIDs),
		Catalog:                   s.repo.GachaItems(),
		StickerPlacements:         placements,
		Letters:                   letters,
		RealTickets:               tickets,
	}, nil
}

func (s *Service) resolveDay(learningDay string) string {
	if learningDay == "" {
		return s.defaultToday()
	}
	return learningDay
}

func previousDayKey(day string) (string, error) {
	parsed, err := time.Parse("2006-01-02", day)
	if err != nil {
		return "", fmt.Errorf("invalid learning day %q: %w", day, err)
	}
	return parsed.AddDate(0, 0, -1).Format("2006-01-02"), nil
}

func (s *Service) findCatalogItem(id string) (curriculum.GachaItem, bool) {
	for _, it := range s.repo.GachaItems() {
		if it.ID == id {
			return it, true
		}
	}
	return curriculum.GachaItem{}, false
}

func (s *Service) itemsByRarity(rarity int) []curriculum.GachaItem {
	var out []curriculum.GachaItem
	for _, it := range s.repo.GachaItems() {
		if it.Rarity == rarity {
			out = append(out, it)
		}
	}
	return out
}

func isLetterUnlocked(l curriculum.SecretLetter, masteredChars map[string]bool) bool {
	if len(l.RequiredChars) == 0 {
		return false
	}
	for _, ch := range l.RequiredChars {
		if !masteredChars[ch] {
			return false
		}
	}
	return true
}

func clamp01(v float64) float64 {
	if v < 0.05 {
		return 0.05
	}
	if v > 0.95 {
		return 0.95
	}
	return v
}
