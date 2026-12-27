package postgres

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/reward"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var _ reward.Store = (*Store)(nil)

type Store struct {
	pool *pgxpool.Pool
}

func NewStore(pool *pgxpool.Pool) *Store {
	return &Store{pool: pool}
}

func (s *Store) GetWallet(ctx context.Context, childID string) (reward.WalletRecord, bool, error) {
	var w reward.WalletRecord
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
			return reward.WalletRecord{}, false, nil
		}
		return reward.WalletRecord{}, false, err
	}
	if lastLogin != nil {
		w.LastLoginDate = *lastLogin
	}
	if err := unmarshalWalletSlices(&w, accRaw, furRaw, ownRaw, stkRaw, ltrRaw); err != nil {
		return reward.WalletRecord{}, false, err
	}
	return normalizeWallet(w), true, nil
}

func (s *Store) SaveWallet(ctx context.Context, w reward.WalletRecord) error {
	w = normalizeWallet(w)
	accRaw, furRaw, ownRaw, stkRaw, ltrRaw, err := marshalWalletSlices(w)
	if err != nil {
		return err
	}
	var lastDate any
	if w.LastLoginDate != "" {
		lastDate = w.LastLoginDate
	}
	_, err = s.pool.Exec(ctx, `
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

func (s *Store) ListRealTickets(ctx context.Context, childID string) ([]reward.RealRewardTicket, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, title, required_crowns, redeemed
		FROM real_reward_tickets WHERE child_id = $1 ORDER BY sort_order ASC`, childID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]reward.RealRewardTicket, 0)
	for rows.Next() {
		var t reward.RealRewardTicket
		if err := rows.Scan(&t.ID, &t.Title, &t.RequiredCrowns, &t.Redeemed); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) SaveRealTickets(ctx context.Context, childID string, tickets []reward.RealRewardTicket) error {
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

func unmarshalWalletSlices(w *reward.WalletRecord, accRaw, furRaw, ownRaw, stkRaw, ltrRaw []byte) error {
	if len(accRaw) > 0 {
		if err := json.Unmarshal(accRaw, &w.EquippedAccessories); err != nil {
			return err
		}
	}
	if len(furRaw) > 0 {
		if err := json.Unmarshal(furRaw, &w.RoomFurniture); err != nil {
			return err
		}
	}
	if len(ownRaw) > 0 {
		if err := json.Unmarshal(ownRaw, &w.OwnedItemIDs); err != nil {
			return err
		}
	}
	if len(stkRaw) > 0 {
		if err := json.Unmarshal(stkRaw, &w.StickerPlacements); err != nil {
			return err
		}
	}
	if len(ltrRaw) > 0 {
		if err := json.Unmarshal(ltrRaw, &w.ReadLetterIDs); err != nil {
			return err
		}
	}
	return nil
}

func marshalWalletSlices(w reward.WalletRecord) ([]byte, []byte, []byte, []byte, []byte, error) {
	accRaw, err := json.Marshal(w.EquippedAccessories)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	furRaw, err := json.Marshal(w.RoomFurniture)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	ownRaw, err := json.Marshal(w.OwnedItemIDs)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	stkRaw, err := json.Marshal(w.StickerPlacements)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	ltrRaw, err := json.Marshal(w.ReadLetterIDs)
	if err != nil {
		return nil, nil, nil, nil, nil, err
	}
	return accRaw, furRaw, ownRaw, stkRaw, ltrRaw, nil
}

func normalizeWallet(w reward.WalletRecord) reward.WalletRecord {
	if w.EquippedAccessories == nil {
		w.EquippedAccessories = []string{}
	}
	if w.RoomFurniture == nil {
		w.RoomFurniture = []string{}
	}
	if w.OwnedItemIDs == nil {
		w.OwnedItemIDs = []string{}
	}
	if w.StickerPlacements == nil {
		w.StickerPlacements = []reward.StickerPlacement{}
	}
	if w.ReadLetterIDs == nil {
		w.ReadLetterIDs = []string{}
	}
	return w
}
