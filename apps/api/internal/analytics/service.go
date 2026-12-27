package analytics

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
	"github.com/Keita-0025/fuwastudy/apps/api/internal/pdca"
)

var jstLoc = time.FixedZone("Asia/Tokyo", 9*60*60)

type PDCAReader interface {
	ListProgress(ctx context.Context, childID string) ([]pdca.SkillProgress, error)
	ListAttempts(ctx context.Context, childID string) ([]pdca.AttemptRecord, error)
	ListCycles(ctx context.Context, childID string) ([]pdca.PDCACycle, error)
	ListHandwritings(ctx context.Context, childID string) ([]pdca.HandwritingRecord, error)
}

type Service struct {
	repo       *curriculum.Repository
	pdcaReader PDCAReader
}

func NewService(repo *curriculum.Repository, pdcaReader PDCAReader) *Service {
	return &Service{repo: repo, pdcaReader: pdcaReader}
}

func (s *Service) BuildDashboard(ctx context.Context, childID string) (DashboardReport, error) {
	progressList, err := s.pdcaReader.ListProgress(ctx, childID)
	if err != nil {
		return DashboardReport{}, err
	}
	attempts, err := s.pdcaReader.ListAttempts(ctx, childID)
	if err != nil {
		return DashboardReport{}, err
	}
	cycles, err := s.pdcaReader.ListCycles(ctx, childID)
	if err != nil {
		return DashboardReport{}, err
	}
	handwritings, err := s.pdcaReader.ListHandwritings(ctx, childID)
	if err != nil {
		return DashboardReport{}, err
	}

	progMap := make(map[string]pdca.SkillProgress, len(progressList))
	for _, p := range progressList {
		progMap[p.SkillID] = p
	}

	type skillAgg struct {
		attempts int
		correct  int
		totalMs  int
	}
	aggBySkill := make(map[string]*skillAgg)
	aggByLayer := map[int]*skillAgg{1: {}, 2: {}, 3: {}}

	var sumLE5Total, sumLE5Count int
	var sumGE6Total, sumGE6Count int

	type confKey struct {
		subject  string
		expected string
		selected string
	}
	confCounts := make(map[confKey]int)

	for _, a := range attempts {
		if a.IgnoredRapidTap {
			continue
		}
		sa := aggBySkill[a.SkillID]
		if sa == nil {
			sa = &skillAgg{}
			aggBySkill[a.SkillID] = sa
		}
		sa.attempts++
		sa.totalMs += a.ResponseMs
		if a.IsCorrect {
			sa.correct++
		}

		if sk, ok := s.repo.Skill(a.SkillID); ok {
			la := aggByLayer[sk.Layer]
			if la != nil {
				la.attempts++
				la.totalMs += a.ResponseMs
				if a.IsCorrect {
					la.correct++
				}
			}
		}

		if a.SubjectID == "math" {
			switch a.DifficultyTag {
			case "sum_le_5":
				sumLE5Total += a.ResponseMs
				sumLE5Count++
			case "sum_ge_6":
				sumGE6Total += a.ResponseMs
				sumGE6Count++
			}
		}

		if !a.IsCorrect && a.ExpectedID != "" && a.SelectedID != "" && a.ExpectedID != a.SelectedID {
			expLabel := s.optionLabel(a.QuestionID, a.ExpectedID)
			selLabel := s.optionLabel(a.QuestionID, a.SelectedID)
			if expLabel != "" && selLabel != "" && expLabel != selLabel {
				confCounts[confKey{subject: a.SubjectID, expected: expLabel, selected: selLabel}]++
			}
		}
	}

	layerNames := map[int]string{
		1: "層1：道具（文字・数・時計・英語音）",
		2: "層2：文章理解（文字→意味・映像）",
		3: "層3：考える（なんでこうなるの？）",
	}
	layerTotals := map[int]int{1: 0, 2: 0, 3: 0}
	layerPractice := map[int]int{1: 0, 2: 0, 3: 0}
	layerMastered := map[int]int{1: 0, 2: 0, 3: 0}

	skillStats := make([]SkillStat, 0)
	subjectProgress := map[string]int{}
	subjectTotals := map[string]int{}

	for _, sk := range s.repo.Skills() {
		layerTotals[sk.Layer]++
		subjectTotals[sk.SubjectID]++
		p := progMap[sk.ID]
		if p.PracticeCleared {
			layerPractice[sk.Layer]++
			subjectProgress[sk.SubjectID]++
		}
		if p.SelfMastered {
			layerMastered[sk.Layer]++
		}

		sa := aggBySkill[sk.ID]
		attemptsCount := 0
		acc := 0.0
		avgMs := 0
		if sa != nil && sa.attempts > 0 {
			attemptsCount = sa.attempts
			acc = round1(float64(sa.correct) * 100 / float64(sa.attempts))
			avgMs = sa.totalMs / sa.attempts
		}

		status := "unmastered"
		if p.SelfMastered && avgMs > 0 && avgMs <= 2500 && acc >= 80 {
			status = "automated"
		} else if p.PracticeCleared || attemptsCount > 0 {
			status = "hesitant"
		}

		if attemptsCount > 0 || p.PracticeCleared || p.SelfMastered {
			skillStats = append(skillStats, SkillStat{
				SkillID:         sk.ID,
				SubjectID:       sk.SubjectID,
				Layer:           sk.Layer,
				Label:           sk.Title,
				Attempts:        attemptsCount,
				AccuracyPct:     acc,
				AvgResponseMs:   avgMs,
				Status:          status,
				PracticeCleared: p.PracticeCleared,
				SelfMastered:    p.SelfMastered,
			})
		}
	}

	sort.Slice(skillStats, func(i, j int) bool {
		if skillStats[i].Status != skillStats[j].Status {
			return statusRank(skillStats[i].Status) < statusRank(skillStats[j].Status)
		}
		return skillStats[i].AvgResponseMs > skillStats[j].AvgResponseMs
	})

	heatmap := make([]LayerHeatmap, 0, 3)
	for layer := 1; layer <= 3; layer++ {
		la := aggByLayer[layer]
		acc := 0.0
		avgMs := 0
		if la.attempts > 0 {
			acc = round1(float64(la.correct) * 100 / float64(la.attempts))
			avgMs = la.totalMs / la.attempts
		}
		heatmap = append(heatmap, LayerHeatmap{
			Layer:           layer,
			Name:            layerNames[layer],
			TotalSkills:     layerTotals[layer],
			PracticeCleared: layerPractice[layer],
			SelfMastered:    layerMastered[layer],
			AccuracyPct:     acc,
			AvgResponseMs:   avgMs,
		})
	}

	latencyGaps := make([]LatencyGap, 0)
	if sumLE5Count > 0 && sumGE6Count > 0 {
		fastMs := sumLE5Total / sumLE5Count
		slowMs := sumGE6Total / sumGE6Count
		if fastMs > 0 {
			ratio := round1(float64(slowMs) / float64(fastMs))
			if ratio >= 1.8 {
				latencyGaps = append(latencyGaps, LatencyGap{
					SubjectID: "math",
					Title:     "たし算の反応時間ギャップ（指依存サイン）",
					FastLabel: "和≦5",
					FastMs:    fastMs,
					SlowLabel: "和≧6",
					SlowMs:    slowMs,
					Ratio:     ratio,
					Insight:   fmt.Sprintf("和≦5は平均%.1f秒ですが、和≧6は平均%.1f秒（%.1f倍）かかっており、10の補数・いちご箱でのイメージ化が効果的です。", float64(fastMs)/1000, float64(slowMs)/1000, ratio),
				})
			}
		}
	}

	confusionPairs := make([]ConfusionPair, 0, len(confCounts))
	for k, cnt := range confCounts {
		confusionPairs = append(confusionPairs, ConfusionPair{
			SubjectID:    k.subject,
			Expected:     k.expected,
			ConfusedWith: k.selected,
			Count:        cnt,
		})
	}
	sort.Slice(confusionPairs, func(i, j int) bool {
		if confusionPairs[i].Count != confusionPairs[j].Count {
			return confusionPairs[i].Count > confusionPairs[j].Count
		}
		return confusionPairs[i].Expected < confusionPairs[j].Expected
	})

	pdcaHistory := make([]PDCAHistoryItem, 0, len(cycles))
	for _, c := range cycles {
		label := c.SkillID
		if sk, ok := s.repo.Skill(c.SkillID); ok {
			label = sk.Title
		}
		masteredAt := ""
		if c.MasteredAt != nil {
			masteredAt = c.MasteredAt.Format(time.RFC3339)
		}
		pdcaHistory = append(pdcaHistory, PDCAHistoryItem{
			ID:            c.ID,
			SkillID:       c.SkillID,
			SkillLabel:    label,
			StumbledAt:    c.StumbledAt.Format(time.RFC3339),
			DiscoveryType: c.DiscoveryType,
			RevengePassed: c.RevengePassed,
			MasteredAt:    masteredAt,
		})
	}

	gallery := make([]HandwritingItem, 0, len(handwritings))
	for _, hw := range handwritings {
		gallery = append(gallery, HandwritingItem{
			ID:         hw.ID,
			SkillID:    hw.SkillID,
			TargetChar: hw.TargetChar,
			Score:      hw.Score,
			Passed:     hw.Passed,
			ImageURL:   hw.ImageURL,
			CreatedAt:  hw.CreatedAt.Format(time.RFC3339),
		})
	}

	twoMonthGoals := []TwoMonthGoal{
		makeGoal("goal_hiragana", "ひらがな46音（読み制覇＋書き入口）", subjectProgress["japanese"], max(1, subjectTotals["japanese"])),
		makeGoal("goal_english", "英語 A〜Z の音と形（フォニックス）", subjectProgress["english"], max(1, subjectTotals["english"])),
		makeGoal("goal_math", "算数 10までの数・補数・1桁計算", subjectProgress["math"], max(1, subjectTotals["math"])),
		makeGoal("goal_clock", "時計 何時・何時半", subjectProgress["clock"], max(1, subjectTotals["clock"])),
	}

	return DashboardReport{
		LayerHeatmap:       heatmap,
		SkillStats:         skillStats,
		LatencyGaps:        latencyGaps,
		ConfusionPairs:     confusionPairs,
		PDCAHistory:        pdcaHistory,
		HandwritingGallery: gallery,
		TwoMonthGoals:      twoMonthGoals,
	}, nil
}

func (s *Service) BuildDailyPositiveSummary(ctx context.Context, childID string, day time.Time) (DailyPositiveSummary, error) {
	dash, err := s.BuildDashboard(ctx, childID)
	if err != nil {
		return DailyPositiveSummary{}, err
	}
	attempts, err := s.pdcaReader.ListAttempts(ctx, childID)
	if err != nil {
		return DailyPositiveSummary{}, err
	}
	cycles, err := s.pdcaReader.ListCycles(ctx, childID)
	if err != nil {
		return DailyPositiveSummary{}, err
	}
	handwritings, err := s.pdcaReader.ListHandwritings(ctx, childID)
	if err != nil {
		return DailyPositiveSummary{}, err
	}

	dayStr := day.In(jstLoc).Format("2006-01-02")
	summary := DailyPositiveSummary{}
	clearedSet := map[string]bool{}
	for _, a := range attempts {
		if a.IgnoredRapidTap {
			continue
		}
		if a.AnsweredAt.In(jstLoc).Format("2006-01-02") == dayStr {
			summary.TodayAttempts++
			if a.IsCorrect {
				if sk, ok := s.repo.Skill(a.SkillID); ok && !clearedSet[sk.Label] {
					clearedSet[sk.Label] = true
					summary.NewlyClearedLabels = append(summary.NewlyClearedLabels, sk.Label)
				}
			}
		}
	}

	for _, c := range cycles {
		if c.RevengePassed && c.RevengePassedAt != nil && c.RevengePassedAt.In(jstLoc).Format("2006-01-02") == dayStr && len(summary.RevengeLabels) < 3 {
			label := c.SkillID
			if sk, ok := s.repo.Skill(c.SkillID); ok {
				label = sk.Title
			}
			summary.RevengeLabels = append(summary.RevengeLabels, label)
		}
	}

	bestScore := -1
	for _, hw := range handwritings {
		if hw.CreatedAt.In(jstLoc).Format("2006-01-02") == dayStr && hw.Score > bestScore && hw.ImageURL != "" {
			bestScore = hw.Score
			summary.BestHandwritingURL = hw.ImageURL
			summary.BestHandwritingChr = hw.TargetChar
		}
	}

	for _, st := range dash.SkillStats {
		if !st.SelfMastered && len(summary.TryingSkillLabels) < 2 {
			summary.TryingSkillLabels = append(summary.TryingSkillLabels, st.Label)
		}
	}

	if len(dash.ConfusionPairs) > 0 {
		cp := dash.ConfusionPairs[0]
		summary.TopConfusionHint = fmt.Sprintf("「%s」と「%s」の見分けにチャレンジ中！", cp.Expected, cp.ConfusedWith)
	}

	return summary, nil
}

func (s *Service) optionLabel(questionID, optionID string) string {
	if q, ok := s.repo.Question(questionID); ok {
		for _, opt := range q.Options {
			if opt.ID == optionID {
				return opt.Label
			}
		}
	}
	return strings.TrimPrefix(optionID, "opt_")
}

func makeGoal(id, label string, cur, target int) TwoMonthGoal {
	pct := round1(math.Min(100, float64(cur)*100/float64(target)))
	return TwoMonthGoal{ID: id, Label: label, Current: cur, Target: target, Percent: pct}
}

func statusRank(st string) int {
	switch st {
	case "unmastered":
		return 0
	case "hesitant":
		return 1
	default:
		return 2
	}
}

func round1(v float64) float64 {
	return math.Round(v*10) / 10
}
