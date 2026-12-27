package reward

import (
	"context"
	"encoding/json"
	"errors"
	"sync"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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

type PostgresStore struct {
	pool *pgxpool.Pool
}

func NewPostgresStore(pool *pgxpool.Pool) *PostgresStore {
	return &PostgresStore{pool: pool}
}

func (s *PostgresStore) GetWallet(ctx context.Context, childID string) (WalletRecord, bool, error) {
	var w WalletRecord
	var lastLogin *string
	var accRaw, furRaw, ownRaw, stkRaw, ltrRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT child_id, stones, shards, gacha_tickets, pity_counter, login_streak,
		       TO_CHAR(last_login_date, 'YYYY-MM-DD'), theme_id,
		       equipped_accessories_json, room_furniture_json, owned_item_ids_json,
		       sticker_placements_json, read_letter_ids_json
		FROM reward_wallets WHERE child_id = $1`, childID).
		Scan(&w.ChildID, &w.Stones, &w.Shards, &w.GachaTickets, &w.PityCounter, &w.LoginStreak,
			&lastLogin, &w.ThemeID, &accRaw, &furRaw, &ownRaw, &stkRaw, &ltrRaw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return WalletRecord{}, false, nil
		}
		return WalletRecord{}, false, err
	}
	if lastLogin != nil {
		w.LastLoginDate = *lastLogin
	}
	_ = json.Unmarshal(accRaw, &w.EquippedAccessories)
	_ = json.Unmarshal(furRaw, &w.RoomFurniture)
	_ = json.Unmarshal(ownRaw, &w.OwnedItemIDs)
	_ = json.Unmarshal(stkRaw, &w.StickerPlacements)
	_ = json.Unmarshal(ltrRaw, &w.ReadLetterIDs)
	return cloneWallet(w), true, nil
}

func (s *PostgresStore) SaveWallet(ctx context.Context, w WalletRecord) error {
	w = cloneWallet(w)
	accRaw, _ := json.Marshal(w.EquippedAccessories)
	furRaw, _ := json.Marshal(w.RoomFurniture)
	ownRaw, _ := json.Marshal(w.OwnedItemIDs)
	stkRaw, _ := json.Marshal(w.StickerPlacements)
	ltrRaw, _ := json.Marshal(w.ReadLetterIDs)
	var lastDate any = nil
	if w.LastLoginDate != "" {
		lastDate = w.LastLoginDate
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO reward_wallets (
			child_id, stones, shards, gacha_tickets, pity_counter, login_streak, last_login_date,
			theme_id, equipped_accessories_json, room_furniture_json, owned_item_ids_json,
			sticker_placements_json, read_letter_ids_json, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,NOW())
		ON CONFLICT (child_id) DO UPDATE SET
			stones = EXCLUDED.stones,
			shards = EXCLUDED.shards,
			gacha_tickets = EXCLUDED.gacha_tickets,
			pity_counter = EXCLUDED.pity_counter,
			login_streak = EXCLUDED.login_streak,
			last_login_date = EXCLUDED.last_login_date,
			theme_id = EXCLUDED.theme_id,
			equipped_accessories_json = EXCLUDED.equipped_accessories_json,
			room_furniture_json = EXCLUDED.room_furniture_json,
			owned_item_ids_json = EXCLUDED.owned_item_ids_json,
			sticker_placements_json = EXCLUDED.sticker_placements_json,
			read_letter_ids_json = EXCLUDED.read_letter_ids_json,
			updated_at = NOW()`,
		w.ChildID, w.Stones, w.Shards, w.GachaTickets, w.PityCounter, w.LoginStreak, lastDate,
		w.ThemeID, accRaw, furRaw, ownRaw, stkRaw, ltrRaw)
	return err
}

func (s *PostgresStore) ListRealTickets(ctx context.Context, childID string) ([]RealRewardTicket, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, title, required_crowns, redeemed
		FROM real_reward_tickets WHERE child_id = $1 ORDER BY sort_order ASC`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]RealRewardTicket, 0)
	for rows.Next() {
		var t RealRewardTicket
		if err := rows.Scan(&t.ID, &t.Title, &t.RequiredCrowns, &t.Redeemed); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *PostgresStore) SaveRealTickets(ctx context.Context, childID string, tickets []RealRewardTicket) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM real_reward_tickets WHERE child_id = $1`, childID); err != nil {
		return err
	}
	for i, t := range tickets {
		if _, err := tx.Exec(ctx, `
			INSERT INTO real_reward_tickets (id, child_id, title, required_crowns, redeemed, sort_order, updated_at)
			VALUES ($1,$2,$3,$4,$5,$6,NOW())`,
			t.ID, childID, t.Title, t.RequiredCrowns, t.Redeemed, i); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
