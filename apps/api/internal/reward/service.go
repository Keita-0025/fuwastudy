package reward

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"math/big"
	"slices"
	"sync"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/character"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/platform"
)

var jstLoc = time.FixedZone("Asia/Tokyo", 9*60*60)

type ProgressReader interface {
	MasteredHiraganaChars(ctx context.Context, childID string) (map[string]bool, error)
	CrownCount(ctx context.Context, childID string) (int, error)
}

type Service struct {
	mu       sync.Mutex
	repo     *curriculum.Repository
	store    Store
	progress ProgressReader
	clock    platform.Clock
	randInt  func(n int) int
}

func NewService(repo *curriculum.Repository, store Store, progress ProgressReader, clock platform.Clock) *Service {
	return &Service{
		repo:     repo,
		store:    store,
		progress: progress,
		clock:    clock,
		randInt:  cryptoRandInt,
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
		return cloneWallet(w), nil
	}
	w = WalletRecord{
		ChildID:             childID,
		Stones:              60,
		Shards:              0,
		GachaTickets:        0,
		PityCounter:         0,
		LoginStreak:         0,
		ThemeID:             "sky",
		EquippedAccessories: []string{"acc_ribbon"},
		RoomFurniture:       []string{"fur_plush"},
		OwnedItemIDs:        []string{"stk_star", "stk_ribbon", "acc_ribbon", "fur_plush"},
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

func (s *Service) GetState(ctx context.Context, childID string) (RewardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return RewardState{}, err
	}
	return s.buildState(ctx, w)
}

func (s *Service) ClaimDailyLoginBonus(ctx context.Context, childID string) (LoginBonusResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return LoginBonusResult{}, err
	}
	nowJST := s.clock.Now().In(jstLoc)
	today := nowJST.Format("2006-01-02")
	if w.LastLoginDate == today {
		st, err := s.buildState(ctx, w)
		return LoginBonusResult{
			AlreadyClaimed: true,
			LoginStreak:    w.LoginStreak,
			State:          st,
		}, err
	}

	yesterday := nowJST.AddDate(0, 0, -1).Format("2006-01-02")
	if w.LastLoginDate == yesterday {
		w.LoginStreak++
	} else {
		w.LoginStreak = 1
	}
	w.LastLoginDate = today
	w.Stones += DailyLoginBonusStones

	ticketAwarded := false
	if w.LoginStreak%StreakTicketThreshold == 0 {
		w.GachaTickets++
		ticketAwarded = true
	}

	if err := s.store.SaveWallet(ctx, w); err != nil {
		return LoginBonusResult{}, err
	}
	st, err := s.buildState(ctx, w)
	return LoginBonusResult{
		AlreadyClaimed: false,
		StonesAwarded:  DailyLoginBonusStones,
		TicketAwarded:  ticketAwarded,
		LoginStreak:    w.LoginStreak,
		State:          st,
	}, err
}

func (s *Service) PullGacha(ctx context.Context, childID string, useTicket bool) (GachaPullResult, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return GachaPullResult{}, err
	}
	if useTicket {
		if w.GachaTickets <= 0 {
			return GachaPullResult{}, errors.New("ガチャチケットがありません")
		}
		w.GachaTickets--
	} else {
		if w.Stones < GachaCostStones {
			return GachaPullResult{}, errors.New("ほしのしずくが たりません")
		}
		w.Stones -= GachaCostStones
	}

	pityTriggered := false
	targetRarity := 1
	if w.PityCounter+1 >= GachaPityThreshold {
		targetRarity = 3
		pityTriggered = true
	} else {
		roll := s.randInt(100)
		switch {
		case roll < 10:
			targetRarity = 3
		case roll < 40:
			targetRarity = 2
		default:
			targetRarity = 1
		}
	}

	pool := s.itemsByRarity(targetRarity)
	if len(pool) == 0 {
		return GachaPullResult{}, fmt.Errorf("no gacha items for rarity %d", targetRarity)
	}
	picked := pool[s.randInt(len(pool))]

	if picked.Rarity == 3 {
		w.PityCounter = 0
	} else {
		w.PityCounter++
	}

	isDuplicate := slices.Contains(w.OwnedItemIDs, picked.ID)
	shardsAwarded := 0
	if isDuplicate {
		switch picked.Rarity {
		case 3:
			shardsAwarded = DuplicateShardsRarity3
		case 2:
			shardsAwarded = DuplicateShardsRarity2
		default:
			shardsAwarded = DuplicateShardsRarity1
		}
		w.Shards += shardsAwarded
	} else {
		w.OwnedItemIDs = append(w.OwnedItemIDs, picked.ID)
	}

	if err := s.store.SaveWallet(ctx, w); err != nil {
		return GachaPullResult{}, err
	}
	st, err := s.buildState(ctx, w)
	return GachaPullResult{
		Item:          picked,
		IsDuplicate:   isDuplicate,
		ShardsAwarded: shardsAwarded,
		PityTriggered: pityTriggered,
		State:         st,
	}, err
}

func (s *Service) ExchangeShardItem(ctx context.Context, childID, itemID string) (RewardState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w, err := s.ensureWallet(ctx, childID)
	if err != nil {
		return RewardState{}, err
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
	return s.buildState(ctx, w)
}

func (s *Service) UpdateProfile(ctx context.Context, childID string, upd ProfileUpdate) (RewardState, error) {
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
		valid := make([]string, 0, len(upd.EquippedAccessories))
		seen := map[string]bool{}
		for _, id := range upd.EquippedAccessories {
			if seen[id] || !slices.Contains(w.OwnedItemIDs, id) {
				continue
			}
			if item, ok := s.findCatalogItem(id); ok && item.Category == "accessory" {
				valid = append(valid, id)
				seen[id] = true
			}
		}
		w.EquippedAccessories = valid
	}
	if upd.RoomFurniture != nil {
		valid := make([]string, 0, len(upd.RoomFurniture))
		seen := map[string]bool{}
		for _, id := range upd.RoomFurniture {
			if seen[id] || !slices.Contains(w.OwnedItemIDs, id) {
				continue
			}
			if item, ok := s.findCatalogItem(id); ok && (item.Category == "furniture" || item.Category == "mascot_theme") {
				valid = append(valid, id)
				seen[id] = true
			}
		}
		w.RoomFurniture = valid
	}
	if err := s.store.SaveWallet(ctx, w); err != nil {
		return RewardState{}, err
	}
	return s.buildState(ctx, w)
}

func (s *Service) SaveStickerPlacements(ctx context.Context, childID string, placements []StickerPlacement) (RewardState, error) {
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
	return s.buildState(ctx, w)
}

func (s *Service) MarkLetterRead(ctx context.Context, childID, letterID string) (RewardState, error) {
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
	return s.buildState(ctx, w)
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

func (s *Service) buildState(ctx context.Context, w WalletRecord) (RewardState, error) {
	chars, err := s.progress.MasteredHiraganaChars(ctx, w.ChildID)
	if err != nil {
		return RewardState{}, err
	}
	crowns, err := s.progress.CrownCount(ctx, w.ChildID)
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
		tickets[i].CurrentCrowns = crowns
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

	today := s.clock.Now().In(jstLoc).Format("2006-01-02")
	placements := w.StickerPlacements
	if placements == nil {
		placements = []StickerPlacement{}
	}
	return RewardState{
		Stones:              w.Stones,
		Shards:              w.Shards,
		GachaTickets:        w.GachaTickets,
		PityCounter:         w.PityCounter,
		LoginStreak:         w.LoginStreak,
		ClaimedToday:        w.LastLoginDate == today,
		ThemeID:             w.ThemeID,
		EquippedAccessories: nonNilStrings(w.EquippedAccessories),
		RoomFurniture:       nonNilStrings(w.RoomFurniture),
		OwnedItemIDs:        nonNilStrings(w.OwnedItemIDs),
		Catalog:             s.repo.GachaItems(),
		StickerPlacements:   placements,
		Letters:             letters,
		RealTickets:         tickets,
	}, nil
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

func cryptoRandInt(n int) int {
	if n <= 1 {
		return 0
	}
	v, err := rand.Int(rand.Reader, big.NewInt(int64(n)))
	if err != nil {
		return 0
	}
	return int(v.Int64())
}
