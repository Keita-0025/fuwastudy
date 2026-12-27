package reward

import (
	"context"
	"sync"
)

type Store interface {
	GetWallet(ctx context.Context, childID string) (WalletRecord, bool, error)
	SaveWallet(ctx context.Context, w WalletRecord) error
	ListRealTickets(ctx context.Context, childID string) ([]RealRewardTicket, error)
	SaveRealTickets(ctx context.Context, childID string, tickets []RealRewardTicket) error
}

type MemoryStore struct {
	mu      sync.RWMutex
	wallets map[string]WalletRecord
	tickets map[string][]RealRewardTicket
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		wallets: make(map[string]WalletRecord),
		tickets: make(map[string][]RealRewardTicket),
	}
}

func (s *MemoryStore) GetWallet(_ context.Context, childID string) (WalletRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	w, ok := s.wallets[childID]
	return cloneWallet(w), ok, nil
}

func (s *MemoryStore) SaveWallet(_ context.Context, w WalletRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.wallets[w.ChildID] = cloneWallet(w)
	return nil
}

func (s *MemoryStore) ListRealTickets(_ context.Context, childID string) ([]RealRewardTicket, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]RealRewardTicket, len(s.tickets[childID]))
	copy(out, s.tickets[childID])
	return out, nil
}

func (s *MemoryStore) SaveRealTickets(_ context.Context, childID string, tickets []RealRewardTicket) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]RealRewardTicket, len(tickets))
	copy(out, tickets)
	s.tickets[childID] = out
	return nil
}

func cloneWallet(w WalletRecord) WalletRecord {
	w.ClaimedLoginMilestones = nonNilStrings(append([]string(nil), w.ClaimedLoginMilestones...))
	w.ClaimedLearningMilestones = nonNilStrings(append([]string(nil), w.ClaimedLearningMilestones...))
	w.EquippedAccessories = nonNilStrings(append([]string(nil), w.EquippedAccessories...))
	w.RoomFurniture = nonNilStrings(append([]string(nil), w.RoomFurniture...))
	w.OwnedItemIDs = nonNilStrings(append([]string(nil), w.OwnedItemIDs...))
	if w.StickerPlacements == nil {
		w.StickerPlacements = []StickerPlacement{}
	} else {
		w.StickerPlacements = append([]StickerPlacement(nil), w.StickerPlacements...)
	}
	w.ReadLetterIDs = nonNilStrings(append([]string(nil), w.ReadLetterIDs...))
	return w
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
