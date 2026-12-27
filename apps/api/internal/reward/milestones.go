package reward

import (
	"fmt"
	"slices"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

const (
	MilestoneCategoryLoginTotal       = "login_total"
	MilestoneCategoryMasteredSkills   = "mastered_skills"
	MilestoneCategoryCrownTests       = "crown_tests"
	MilestoneCategoryRevengeSuccesses = "revenge_successes"
)

type loginMilestoneDef struct {
	days    int
	stones  int
	tickets int
}

var fixedLoginMilestones = []loginMilestoneDef{
	{days: 5, stones: 20, tickets: 0},
	{days: 10, stones: 30, tickets: 0},
	{days: 20, stones: 40, tickets: 0},
	{days: 30, stones: 50, tickets: 0},
	{days: 50, stones: 80, tickets: 0},
	{days: 100, stones: 100, tickets: 1},
}

type learningMilestoneDef struct {
	id       string
	category string
	title    string
	target   int
	stones   int
}

var learningMilestoneCatalog = []learningMilestoneDef{
	{id: "mastered_5", category: MilestoneCategoryMasteredSkills, title: "マスター 5スキル たっせい", target: 5, stones: 20},
	{id: "mastered_15", category: MilestoneCategoryMasteredSkills, title: "マスター 15スキル たっせい", target: 15, stones: 30},
	{id: "mastered_30", category: MilestoneCategoryMasteredSkills, title: "マスター 30スキル たっせい", target: 30, stones: 50},
	{id: "mastered_46", category: MilestoneCategoryMasteredSkills, title: "マスター 46スキル たっせい", target: 46, stones: 80},
	{id: "mastered_70", category: MilestoneCategoryMasteredSkills, title: "マスター 70スキル たっせい", target: 70, stones: 100},
	{id: "mastered_99", category: MilestoneCategoryMasteredSkills, title: "マスター 99スキル たっせい", target: 99, stones: 150},
	{id: "crown_1", category: MilestoneCategoryCrownTests, title: "はじめての おうかん とっぱ", target: 1, stones: 20},
	{id: "crown_5", category: MilestoneCategoryCrownTests, title: "おうかん 5こ とっぱ", target: 5, stones: 30},
	{id: "crown_10", category: MilestoneCategoryCrownTests, title: "おうかん 10こ とっぱ", target: 10, stones: 40},
	{id: "crown_20", category: MilestoneCategoryCrownTests, title: "おうかん 20こ とっぱ", target: 20, stones: 60},
	{id: "crown_50", category: MilestoneCategoryCrownTests, title: "おうかん 50こ とっぱ", target: 50, stones: 100},
	{id: "revenge_1", category: MilestoneCategoryRevengeSuccesses, title: "はじめての リベンジ せいこう", target: 1, stones: 20},
	{id: "revenge_3", category: MilestoneCategoryRevengeSuccesses, title: "リベンジ 3かい せいこう", target: 3, stones: 30},
	{id: "revenge_10", category: MilestoneCategoryRevengeSuccesses, title: "リベンジ 10かい せいこう", target: 10, stones: 50},
	{id: "revenge_20", category: MilestoneCategoryRevengeSuccesses, title: "リベンジ 20かい せいこう", target: 20, stones: 80},
}

type learningCounts struct {
	masteredSkills   int
	crownTests       int
	revengeSuccesses int
}

func (c learningCounts) valueForCategory(category string) int {
	switch category {
	case MilestoneCategoryMasteredSkills:
		return c.masteredSkills
	case MilestoneCategoryCrownTests:
		return c.crownTests
	case MilestoneCategoryRevengeSuccesses:
		return c.revengeSuccesses
	default:
		return 0
	}
}

func loginMilestonesUpTo(totalDays int) []MilestoneAward {
	awards := make([]MilestoneAward, 0)
	for _, m := range fixedLoginMilestones {
		if totalDays < m.days {
			break
		}
		awards = append(awards, MilestoneAward{
			ID:            fmt.Sprintf("login_total_%d", m.days),
			Category:      MilestoneCategoryLoginTotal,
			Title:         fmt.Sprintf("るいけい %dにち たっせい！", m.days),
			Target:        m.days,
			StonesAwarded: m.stones,
			TicketAwarded: m.tickets,
		})
	}
	for d := 200; d <= totalDays; d += 100 {
		awards = append(awards, MilestoneAward{
			ID:            fmt.Sprintf("login_total_%d", d),
			Category:      MilestoneCategoryLoginTotal,
			Title:         fmt.Sprintf("るいけい %dにち たっせい！", d),
			Target:        d,
			StonesAwarded: 100,
			TicketAwarded: 1,
		})
	}
	return awards
}

func claimEligibleLoginMilestones(w *WalletRecord) ([]MilestoneAward, int, int) {
	awards := make([]MilestoneAward, 0)
	totalStones := 0
	totalTickets := 0
	for _, m := range loginMilestonesUpTo(w.TotalLoginDays) {
		if slices.Contains(w.ClaimedLoginMilestones, m.ID) {
			continue
		}
		w.ClaimedLoginMilestones = append(w.ClaimedLoginMilestones, m.ID)
		awards = append(awards, m)
		totalStones += m.StonesAwarded
		totalTickets += m.TicketAwarded
	}
	return awards, totalStones, totalTickets
}

func claimEligibleLearningMilestones(w *WalletRecord, counts learningCounts) ([]MilestoneAward, int) {
	awards := make([]MilestoneAward, 0)
	totalStones := 0
	for _, m := range learningMilestoneCatalog {
		if counts.valueForCategory(m.category) < m.target {
			continue
		}
		if slices.Contains(w.ClaimedLearningMilestones, m.id) {
			continue
		}
		w.ClaimedLearningMilestones = append(w.ClaimedLearningMilestones, m.id)
		awards = append(awards, MilestoneAward{
			ID:            m.id,
			Category:      m.category,
			Title:         m.title,
			Target:        m.target,
			StonesAwarded: m.stones,
		})
		totalStones += m.stones
	}
	return awards, totalStones
}

func buildLearningMilestoneViews(claimed []string, counts learningCounts) []LearningMilestoneView {
	views := make([]LearningMilestoneView, 0, len(learningMilestoneCatalog))
	for _, m := range learningMilestoneCatalog {
		views = append(views, LearningMilestoneView{
			ID:           m.id,
			Category:     m.category,
			Title:        m.title,
			Target:       m.target,
			Current:      counts.valueForCategory(m.category),
			StonesReward: m.stones,
			Claimed:      slices.Contains(claimed, m.id),
		})
	}
	return views
}

func filterUnownedItems(pool []curriculum.GachaItem, ownedIDs []string) []curriculum.GachaItem {
	unowned := make([]curriculum.GachaItem, 0, len(pool))
	for _, item := range pool {
		if !slices.Contains(ownedIDs, item.ID) {
			unowned = append(unowned, item)
		}
	}
	return unowned
}
