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
	var loginMilRaw, learnMilRaw, accRaw, furRaw, ownRaw, stkRaw, ltrRaw []byte
	err := s.pool.QueryRow(ctx, `
		SELECT child_id, stones, shards, gacha_tickets, pity_counter, login_streak,
		       total_login_days, max_login_streak, TO_CHAR(last_login_date, 'YYYY-MM-DD'),
		       claimed_login_milestones_json, claimed_learning_milestones_json,
		       daily_practice_stones_date, daily_practice_stones_earned, theme_id,
		       equipped_accessories_json, room_furniture_json, owned_item_ids_json,
		       sticker_placements_json, read_letter_ids_json
		FROM reward_wallets WHERE child_id = $1`, childID).
		Scan(&w.ChildID, &w.Stones, &w.Shards, &w.GachaTickets, &w.PityCounter, &w.LoginStreak,
			&w.TotalLoginDays, &w.MaxLoginStreak, &lastLogin,
			&loginMilRaw, &learnMilRaw,
			&w.DailyPracticeStonesDate, &w.DailyPracticeStonesEarned, &w.ThemeID,
			&accRaw, &furRaw, &ownRaw, &stkRaw, &ltrRaw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return reward.WalletRecord{}, false, nil
		}
		return reward.WalletRecord{}, false, err
	}
	if lastLogin != nil {
		w.LastLoginDate = *lastLogin
	}
	if err := unmarshalWalletSlices(&w, walletJSONBlobs{
		loginMilestones:    loginMilRaw,
		learningMilestones: learnMilRaw,
		accessories:        accRaw,
		furniture:          furRaw,
		ownedItems:         ownRaw,
		stickers:           stkRaw,
		letters:            ltrRaw,
	}); err != nil {
		return reward.WalletRecord{}, false, err
	}
	return normalizeWallet(w), true, nil
}

func (s *Store) SaveWallet(ctx context.Context, w reward.WalletRecord) error {
	w = normalizeWallet(w)
	blobs, err := marshalWalletSlices(w)
	if err != nil {
		return err
	}
	var lastDate any
	if w.LastLoginDate != "" {
		lastDate = w.LastLoginDate
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO reward_wallets (
			child_id, stones, shards, gacha_tickets, pity_counter, login_streak,
			total_login_days, max_login_streak, last_login_date,
			claimed_login_milestones_json, claimed_learning_milestones_json,
			daily_practice_stones_date, daily_practice_stones_earned,
			theme_id, equipped_accessories_json, room_furniture_json, owned_item_ids_json,
			sticker_placements_json, read_letter_ids_json, updated_at
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,NOW())
		ON CONFLICT (child_id) DO UPDATE SET
			stones = EXCLUDED.stones,
			shards = EXCLUDED.shards,
			gacha_tickets = EXCLUDED.gacha_tickets,
			pity_counter = EXCLUDED.pity_counter,
			login_streak = EXCLUDED.login_streak,
			total_login_days = EXCLUDED.total_login_days,
			max_login_streak = EXCLUDED.max_login_streak,
			last_login_date = EXCLUDED.last_login_date,
			claimed_login_milestones_json = EXCLUDED.claimed_login_milestones_json,
			claimed_learning_milestones_json = EXCLUDED.claimed_learning_milestones_json,
			daily_practice_stones_date = EXCLUDED.daily_practice_stones_date,
			daily_practice_stones_earned = EXCLUDED.daily_practice_stones_earned,
			theme_id = EXCLUDED.theme_id,
			equipped_accessories_json = EXCLUDED.equipped_accessories_json,
			room_furniture_json = EXCLUDED.room_furniture_json,
			owned_item_ids_json = EXCLUDED.owned_item_ids_json,
			sticker_placements_json = EXCLUDED.sticker_placements_json,
			read_letter_ids_json = EXCLUDED.read_letter_ids_json,
			updated_at = NOW()`,
		w.ChildID, w.Stones, w.Shards, w.GachaTickets, w.PityCounter, w.LoginStreak,
		w.TotalLoginDays, w.MaxLoginStreak, lastDate,
		blobs.loginMilestones, blobs.learningMilestones,
		w.DailyPracticeStonesDate, w.DailyPracticeStonesEarned,
		w.ThemeID, blobs.accessories, blobs.furniture, blobs.ownedItems, blobs.stickers, blobs.letters)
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

type walletJSONBlobs struct {
	loginMilestones    []byte
	learningMilestones []byte
	accessories        []byte
	furniture          []byte
	ownedItems         []byte
	stickers           []byte
	letters            []byte
}

func unmarshalWalletSlices(w *reward.WalletRecord, blobs walletJSONBlobs) error {
	pairs := []struct {
		raw []byte
		dst any
	}{
		{blobs.loginMilestones, &w.ClaimedLoginMilestones},
		{blobs.learningMilestones, &w.ClaimedLearningMilestones},
		{blobs.accessories, &w.EquippedAccessories},
		{blobs.furniture, &w.RoomFurniture},
		{blobs.ownedItems, &w.OwnedItemIDs},
		{blobs.stickers, &w.StickerPlacements},
		{blobs.letters, &w.ReadLetterIDs},
	}
	for _, p := range pairs {
		if len(p.raw) == 0 {
			continue
		}
		if err := json.Unmarshal(p.raw, p.dst); err != nil {
			return err
		}
	}
	return nil
}

func marshalWalletSlices(w reward.WalletRecord) (walletJSONBlobs, error) {
	var blobs walletJSONBlobs
	var err error
	if blobs.loginMilestones, err = json.Marshal(w.ClaimedLoginMilestones); err != nil {
		return walletJSONBlobs{}, err
	}
	if blobs.learningMilestones, err = json.Marshal(w.ClaimedLearningMilestones); err != nil {
		return walletJSONBlobs{}, err
	}
	if blobs.accessories, err = json.Marshal(w.EquippedAccessories); err != nil {
		return walletJSONBlobs{}, err
	}
	if blobs.furniture, err = json.Marshal(w.RoomFurniture); err != nil {
		return walletJSONBlobs{}, err
	}
	if blobs.ownedItems, err = json.Marshal(w.OwnedItemIDs); err != nil {
		return walletJSONBlobs{}, err
	}
	if blobs.stickers, err = json.Marshal(w.StickerPlacements); err != nil {
		return walletJSONBlobs{}, err
	}
	if blobs.letters, err = json.Marshal(w.ReadLetterIDs); err != nil {
		return walletJSONBlobs{}, err
	}
	return blobs, nil
}

func normalizeWallet(w reward.WalletRecord) reward.WalletRecord {
	if w.ClaimedLoginMilestones == nil {
		w.ClaimedLoginMilestones = []string{}
	}
	if w.ClaimedLearningMilestones == nil {
		w.ClaimedLearningMilestones = []string{}
	}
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
