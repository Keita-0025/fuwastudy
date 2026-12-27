package reward

import "github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"

const (
	DailyLoginBonusStones   = 10
	WeeklyStreakBonusStones = 20
	StreakTicketThreshold   = 7
	DailyPracticeStoneLimit = 15
	GachaCostStones         = 50
	GachaPityThreshold      = 10
	ShardExchangeTicketCost = 10
	ShardExchangeTicketID   = "gacha_ticket"
	DuplicateShardsRarity1  = 1
	DuplicateShardsRarity2  = 2
	DuplicateShardsRarity3  = 5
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

type MilestoneAward struct {
	ID            string `json:"id"`
	Category      string `json:"category"`
	Title         string `json:"title"`
	Target        int    `json:"target"`
	StonesAwarded int    `json:"stones_awarded"`
	TicketAwarded int    `json:"ticket_awarded"`
}

type LearningMilestoneView struct {
	ID           string `json:"id"`
	Category     string `json:"category"`
	Title        string `json:"title"`
	Target       int    `json:"target"`
	Current      int    `json:"current"`
	StonesReward int    `json:"stones_reward"`
	Claimed      bool   `json:"claimed"`
}

type PracticeStoneAwardResult struct {
	Awarded      int  `json:"awarded"`
	WalletStones int  `json:"wallet_stones"`
	DailyEarned  int  `json:"daily_earned"`
	DailyLimit   int  `json:"daily_limit"`
	CapReached   bool `json:"cap_reached"`
}

type LearningMilestoneEvalResult struct {
	Awards        []MilestoneAward `json:"awards"`
	StonesAwarded int              `json:"stones_awarded"`
	WalletStones  int              `json:"wallet_stones"`
}

type AttemptRewardItem struct {
	Stones         int
	PracticeCapped bool
}

type AttemptRewardsBatchResult struct {
	AdjustedStones            []int
	TotalStonesAwarded        int
	PracticeStonesCapped      bool
	DailyPracticeStonesEarned int
	DailyPracticeStonesLimit  int
	MilestoneAwards           []MilestoneAward
	WalletStones              int
}

type WalletRecord struct {
	ChildID                   string
	Stones                    int
	Shards                    int
	GachaTickets              int
	PityCounter               int
	LoginStreak               int
	TotalLoginDays            int
	MaxLoginStreak            int
	LastLoginDate             string
	ClaimedLoginMilestones    []string
	ClaimedLearningMilestones []string
	DailyPracticeStonesDate   string
	DailyPracticeStonesEarned int
	ThemeID                   string
	EquippedAccessories       []string
	RoomFurniture             []string
	OwnedItemIDs              []string
	StickerPlacements         []StickerPlacement
	ReadLetterIDs             []string
}

type RewardState struct {
	Stones                    int                     `json:"stones"`
	Shards                    int                     `json:"shards"`
	GachaTickets              int                     `json:"gacha_tickets"`
	PityCounter               int                     `json:"pity_counter"`
	LoginStreak               int                     `json:"login_streak"`
	TotalLoginDays            int                     `json:"total_login_days"`
	MaxLoginStreak            int                     `json:"max_login_streak"`
	ClaimedToday              bool                    `json:"claimed_today"`
	ClaimedLoginMilestones    []string                `json:"claimed_login_milestones"`
	ClaimedLearningMilestones []string                `json:"claimed_learning_milestones"`
	LearningMilestones        []LearningMilestoneView `json:"learning_milestones"`
	DailyPracticeStonesEarned int                     `json:"daily_practice_stones_earned"`
	DailyPracticeStonesLimit  int                     `json:"daily_practice_stones_limit"`
	ThemeID                   string                  `json:"theme_id"`
	EquippedAccessories       []string                `json:"equipped_accessories"`
	RoomFurniture             []string                `json:"room_furniture"`
	OwnedItemIDs              []string                `json:"owned_item_ids"`
	Catalog                   []curriculum.GachaItem  `json:"catalog"`
	StickerPlacements         []StickerPlacement      `json:"sticker_placements"`
	Letters                   []SecretLetterView      `json:"letters"`
	RealTickets               []RealRewardTicket      `json:"real_tickets"`
}

type LoginBonusResult struct {
	AlreadyClaimed         bool             `json:"already_claimed"`
	WelcomeBack            bool             `json:"welcome_back"`
	StonesAwarded          int              `json:"stones_awarded"`
	BaseStonesAwarded      int              `json:"base_stones_awarded"`
	WeeklyBonusStones      int              `json:"weekly_bonus_stones"`
	WeeklyBonusAwarded     bool             `json:"weekly_bonus_awarded"`
	TicketAwarded          bool             `json:"ticket_awarded"`
	TicketsAwarded         int              `json:"tickets_awarded"`
	LoginStreak            int              `json:"login_streak"`
	TotalLoginDays         int              `json:"total_login_days"`
	MaxLoginStreak         int              `json:"max_login_streak"`
	LoginMilestonesAwarded []MilestoneAward `json:"login_milestones_awarded"`
	State                  RewardState      `json:"state"`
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
