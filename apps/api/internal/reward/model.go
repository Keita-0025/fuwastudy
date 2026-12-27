package reward

import "github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"

const (
	DailyLoginBonusStones  = 10
	StreakTicketThreshold  = 7
	GachaCostStones        = 50
	GachaPityThreshold     = 10
	DuplicateShardsRarity1 = 1
	DuplicateShardsRarity2 = 2
	DuplicateShardsRarity3 = 5
)

type StickerPlacement struct {
	ID       string  `json:"id"`
	ItemID   string  `json:"item_id"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Scale    float64 `json:"scale"`
	Rotation float64 `json:"rotation"`
}

type SecretLetterView struct {
	ID            string   `json:"id"`
	SenderType    string   `json:"sender_type"`
	SenderName    string   `json:"sender_name"`
	Title         string   `json:"title"`
	Body          string   `json:"body"`
	RareEnvelope  bool     `json:"rare_envelope"`
	Unlocked      bool     `json:"unlocked"`
	Read          bool     `json:"read"`
	RequiredChars []string `json:"required_chars"`
}

type RealRewardTicket struct {
	ID             string `json:"id"`
	Title          string `json:"title"`
	RequiredCrowns int    `json:"required_crowns"`
	CurrentCrowns  int    `json:"current_crowns"`
	Redeemed       bool   `json:"redeemed"`
}

type WalletRecord struct {
	ChildID             string
	Stones              int
	Shards              int
	GachaTickets        int
	PityCounter         int
	LoginStreak         int
	LastLoginDate       string
	ThemeID             string
	EquippedAccessories []string
	RoomFurniture       []string
	OwnedItemIDs        []string
	StickerPlacements   []StickerPlacement
	ReadLetterIDs       []string
}

type RewardState struct {
	Stones              int                    `json:"stones"`
	Shards              int                    `json:"shards"`
	GachaTickets        int                    `json:"gacha_tickets"`
	PityCounter         int                    `json:"pity_counter"`
	LoginStreak         int                    `json:"login_streak"`
	ClaimedToday        bool                   `json:"claimed_today"`
	ThemeID             string                 `json:"theme_id"`
	EquippedAccessories []string               `json:"equipped_accessories"`
	RoomFurniture       []string               `json:"room_furniture"`
	OwnedItemIDs        []string               `json:"owned_item_ids"`
	Catalog             []curriculum.GachaItem `json:"catalog"`
	StickerPlacements   []StickerPlacement     `json:"sticker_placements"`
	Letters             []SecretLetterView     `json:"letters"`
	RealTickets         []RealRewardTicket     `json:"real_tickets"`
}

type LoginBonusResult struct {
	AlreadyClaimed bool        `json:"already_claimed"`
	StonesAwarded  int         `json:"stones_awarded"`
	TicketAwarded  bool        `json:"ticket_awarded"`
	LoginStreak    int         `json:"login_streak"`
	State          RewardState `json:"state"`
}

type GachaPullResult struct {
	Item          curriculum.GachaItem `json:"item"`
	IsDuplicate   bool                 `json:"is_duplicate"`
	ShardsAwarded int                  `json:"shards_awarded"`
	PityTriggered bool                 `json:"pity_triggered"`
	State         RewardState          `json:"state"`
}

type ProfileUpdate struct {
	ThemeID             string   `json:"theme_id"`
	EquippedAccessories []string `json:"equipped_accessories"`
	RoomFurniture       []string `json:"room_furniture"`
}
