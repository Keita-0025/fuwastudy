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

var layerNames = map[int]string{
	1: "層1：道具（文字・数・時計・英語音）",
	2: "層2：文章理解（文字→意味・映像）",
	3: "層3：考える（なんでこうなるの？）",
}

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

type skillAgg struct {
	attempts int
	correct  int
	totalMs  int
}

type confKey struct {
	subject  string
	expected string
	selected string
}

type attemptAggregation struct {
	bySkill     map[string]*skillAgg
	byLayer     map[int]*skillAgg
	sumLE5Total int
	sumLE5Count int
	sumGE6Total int
	sumGE6Count int
	confCounts  map[confKey]int
}

type skillBuildResult struct {
	skillStats      []SkillStat
	layerTotals     map[int]int
	layerPractice   map[int]int
	layerMastered   map[int]int
	subjectProgress map[string]int
	subjectTotals   map[string]int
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

	agg := s.aggregateAttempts(attempts)
	skillsRes := s.buildSkillStats(progMap, agg.bySkill)

	return DashboardReport{
		LayerHeatmap:       buildLayerHeatmap(agg.byLayer, skillsRes),
		SkillStats:         skillsRes.skillStats,
		LatencyGaps:        buildLatencyGaps(agg),
		ConfusionPairs:     buildConfusionPairs(agg.confCounts),
		PDCAHistory:        s.buildPDCAHistory(cycles),
		HandwritingGallery: buildHandwritingGallery(handwritings),
		TwoMonthGoals:      buildTwoMonthGoals(skillsRes.subjectProgress, skillsRes.subjectTotals),
	}, nil
}

func (s *Service) aggregateAttempts(attempts []pdca.AttemptRecord) attemptAggregation {
	agg := attemptAggregation{
		bySkill:    make(map[string]*skillAgg),
		byLayer:    map[int]*skillAgg{1: {}, 2: {}, 3: {}},
		confCounts: make(map[confKey]int),
	}
	for _, a := range attempts {
		if a.IgnoredRapidTap {
			continue
		}
		recordSkillAttempt(agg.bySkill, a)
		s.recordLayerAttempt(agg.byLayer, a)
		recordMathLatency(&agg, a)
		s.recordConfusionPair(agg.confCounts, a)
	}
	return agg
}

func recordSkillAttempt(bySkill map[string]*skillAgg, a pdca.AttemptRecord) {
	sa := bySkill[a.SkillID]
	if sa == nil {
		sa = &skillAgg{}
		bySkill[a.SkillID] = sa
	}
	sa.attempts++
	sa.totalMs += a.ResponseMs
	if a.IsCorrect {
		sa.correct++
	}
}

func (s *Service) recordLayerAttempt(byLayer map[int]*skillAgg, a pdca.AttemptRecord) {
	sk, ok := s.repo.Skill(a.SkillID)
	if !ok {
		return
	}
	la := byLayer[sk.Layer]
	if la == nil {
		return
	}
	la.attempts++
	la.totalMs += a.ResponseMs
	if a.IsCorrect {
		la.correct++
	}
}

func recordMathLatency(agg *attemptAggregation, a pdca.AttemptRecord) {
	if a.SubjectID != "math" {
		return
	}
	switch a.DifficultyTag {
	case "sum_le_5":
		agg.sumLE5Total += a.ResponseMs
		agg.sumLE5Count++
	case "sum_ge_6":
		agg.sumGE6Total += a.ResponseMs
		agg.sumGE6Count++
	}
}

func (s *Service) recordConfusionPair(confCounts map[confKey]int, a pdca.AttemptRecord) {
	if a.IsCorrect || a.ExpectedID == "" || a.SelectedID == "" || a.ExpectedID == a.SelectedID {
		return
	}
	expLabel := s.optionLabel(a.QuestionID, a.ExpectedID)
	selLabel := s.optionLabel(a.QuestionID, a.SelectedID)
	if expLabel != "" && selLabel != "" && expLabel != selLabel {
		confCounts[confKey{subject: a.SubjectID, expected: expLabel, selected: selLabel}]++
	}
}

func (s *Service) buildSkillStats(progMap map[string]pdca.SkillProgress, aggBySkill map[string]*skillAgg) skillBuildResult {
	res := skillBuildResult{
		skillStats:      make([]SkillStat, 0),
		layerTotals:     map[int]int{1: 0, 2: 0, 3: 0},
		layerPractice:   map[int]int{1: 0, 2: 0, 3: 0},
		layerMastered:   map[int]int{1: 0, 2: 0, 3: 0},
		subjectProgress: map[string]int{},
		subjectTotals:   map[string]int{},
	}

	for _, sk := range s.repo.Skills() {
		res.layerTotals[sk.Layer]++
		res.subjectTotals[sk.SubjectID]++
		p := progMap[sk.ID]
		if p.PracticeCleared {
			res.layerPractice[sk.Layer]++
			res.subjectProgress[sk.SubjectID]++
		}
		if p.SelfMastered {
			res.layerMastered[sk.Layer]++
		}

		stat, include := computeSkillStat(sk, p, aggBySkill[sk.ID])
		if include {
			res.skillStats = append(res.skillStats, stat)
		}
	}

	sort.Slice(res.skillStats, func(i, j int) bool {
		if res.skillStats[i].Status != res.skillStats[j].Status {
			return statusRank(res.skillStats[i].Status) < statusRank(res.skillStats[j].Status)
		}
		return res.skillStats[i].AvgResponseMs > res.skillStats[j].AvgResponseMs
	})
	return res
}

func computeSkillStat(sk curriculum.Skill, p pdca.SkillProgress, sa *skillAgg) (SkillStat, bool) {
	attemptsCount := 0
	acc := 0.0
	avgMs := 0
	if sa != nil && sa.attempts > 0 {
		attemptsCount = sa.attempts
		acc = round1(float64(sa.correct) * 100 / float64(sa.attempts))
		avgMs = sa.totalMs / sa.attempts
	}
	if attemptsCount == 0 && !p.PracticeCleared && !p.SelfMastered {
		return SkillStat{}, false
	}

	status := "unmastered"
	if p.SelfMastered && avgMs > 0 && avgMs <= 2500 && acc >= 80 {
		status = "automated"
	} else if p.PracticeCleared || attemptsCount > 0 {
		status = "hesitant"
	}

	return SkillStat{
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
	}, true
}

func buildLayerHeatmap(aggByLayer map[int]*skillAgg, skillsRes skillBuildResult) []LayerHeatmap {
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
			TotalSkills:     skillsRes.layerTotals[layer],
			PracticeCleared: skillsRes.layerPractice[layer],
			SelfMastered:    skillsRes.layerMastered[layer],
			AccuracyPct:     acc,
			AvgResponseMs:   avgMs,
		})
	}
	return heatmap
}

func buildLatencyGaps(agg attemptAggregation) []LatencyGap {
	latencyGaps := make([]LatencyGap, 0)
	if agg.sumLE5Count == 0 || agg.sumGE6Count == 0 {
		return latencyGaps
	}
	fastMs := agg.sumLE5Total / agg.sumLE5Count
	slowMs := agg.sumGE6Total / agg.sumGE6Count
	if fastMs <= 0 {
		return latencyGaps
	}
	ratio := round1(float64(slowMs) / float64(fastMs))
	if ratio < 1.8 {
		return latencyGaps
	}
	return append(latencyGaps, LatencyGap{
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

func buildConfusionPairs(confCounts map[confKey]int) []ConfusionPair {
	pairs := make([]ConfusionPair, 0, len(confCounts))
	for k, cnt := range confCounts {
		pairs = append(pairs, ConfusionPair{
			SubjectID:    k.subject,
			Expected:     k.expected,
			ConfusedWith: k.selected,
			Count:        cnt,
		})
	}
	sort.Slice(pairs, func(i, j int) bool {
		if pairs[i].Count != pairs[j].Count {
			return pairs[i].Count > pairs[j].Count
		}
		return pairs[i].Expected < pairs[j].Expected
	})
	return pairs
}

func (s *Service) buildPDCAHistory(cycles []pdca.PDCACycle) []PDCAHistoryItem {
	history := make([]PDCAHistoryItem, 0, len(cycles))
	for _, c := range cycles {
		label := c.SkillID
		if sk, ok := s.repo.Skill(c.SkillID); ok {
			label = sk.Title
		}
		masteredAt := ""
		if c.MasteredAt != nil {
			masteredAt = c.MasteredAt.Format(time.RFC3339)
		}
		history = append(history, PDCAHistoryItem{
			ID:            c.ID,
			SkillID:       c.SkillID,
			SkillLabel:    label,
			StumbledAt:    c.StumbledAt.Format(time.RFC3339),
			DiscoveryType: c.DiscoveryType,
			RevengePassed: c.RevengePassed,
			MasteredAt:    masteredAt,
		})
	}
	return history
}

func buildHandwritingGallery(handwritings []pdca.HandwritingRecord) []HandwritingItem {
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
	return gallery
}

func buildTwoMonthGoals(subjectProgress, subjectTotals map[string]int) []TwoMonthGoal {
	return []TwoMonthGoal{
		makeGoal("goal_hiragana", "ひらがな46音（読み制覇＋書き入口）", subjectProgress["japanese"], max(1, subjectTotals["japanese"])),
		makeGoal("goal_english", "英語 A〜Z の音と形（フォニックス）", subjectProgress["english"], max(1, subjectTotals["english"])),
		makeGoal("goal_math", "算数 10までの数・補数・1桁計算", subjectProgress["math"], max(1, subjectTotals["math"])),
		makeGoal("goal_clock", "時計 何時・何時半", subjectProgress["clock"], max(1, subjectTotals["clock"])),
	}
}

func (s *Service) BuildDailyPositiveSummary(ctx context.Context, childID string, day time.Time) (DailyPositiveSummary, error) {
	jstDay := func(t time.Time) string {
		return t.In(jstLoc).Format("2006-01-02")
	}
	return s.BuildDailyPositiveSummaryForDay(ctx, childID, jstDay(day), jstDay)
}

func (s *Service) BuildDailyPositiveSummaryForDay(ctx context.Context, childID, targetDay string, dayOf func(time.Time) string) (DailyPositiveSummary, error) {
	if dayOf == nil {
		dayOf = func(t time.Time) string {
			return t.In(jstLoc).Format("2006-01-02")
		}
	}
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

	todayAttempts, newlyCleared := s.collectTodayAttempts(attempts, targetDay, dayOf)
	bestURL, bestChar := findBestTodayHandwriting(handwritings, targetDay, dayOf)

	summary := DailyPositiveSummary{
		TodayAttempts:      todayAttempts,
		NewlyClearedLabels: newlyCleared,
		RevengeLabels:      s.collectTodayRevenges(cycles, targetDay, dayOf),
		BestHandwritingURL: bestURL,
		BestHandwritingChr: bestChar,
		TryingSkillLabels:  collectTryingSkills(dash.SkillStats),
	}
	if len(dash.ConfusionPairs) > 0 {
		cp := dash.ConfusionPairs[0]
		summary.TopConfusionHint = fmt.Sprintf("「%s」と「%s」の見分けにチャレンジ中！", cp.Expected, cp.ConfusedWith)
	}
	return summary, nil
}

func (s *Service) collectTodayAttempts(attempts []pdca.AttemptRecord, dayStr string, dayOf func(time.Time) string) (int, []string) {
	count := 0
	var newlyCleared []string
	clearedSet := map[string]bool{}
	for _, a := range attempts {
		if a.IgnoredRapidTap || dayOf(a.AnsweredAt) != dayStr {
			continue
		}
		count++
		if !a.IsCorrect {
			continue
		}
		if sk, ok := s.repo.Skill(a.SkillID); ok && !clearedSet[sk.Label] {
			clearedSet[sk.Label] = true
			newlyCleared = append(newlyCleared, sk.Label)
		}
	}
	return count, newlyCleared
}

func (s *Service) collectTodayRevenges(cycles []pdca.PDCACycle, dayStr string, dayOf func(time.Time) string) []string {
	var labels []string
	for _, c := range cycles {
		if len(labels) >= 3 {
			break
		}
		if !c.RevengePassed || c.RevengePassedAt == nil || dayOf(*c.RevengePassedAt) != dayStr {
			continue
		}
		label := c.SkillID
		if sk, ok := s.repo.Skill(c.SkillID); ok {
			label = sk.Title
		}
		labels = append(labels, label)
	}
	return labels
}

func findBestTodayHandwriting(handwritings []pdca.HandwritingRecord, dayStr string, dayOf func(time.Time) string) (string, string) {
	bestScore := -1
	var bestURL, bestChar string
	for _, hw := range handwritings {
		if dayOf(hw.CreatedAt) == dayStr && hw.Score > bestScore && hw.ImageURL != "" {
			bestScore = hw.Score
			bestURL = hw.ImageURL
			bestChar = hw.TargetChar
		}
	}
	return bestURL, bestChar
}

func collectTryingSkills(stats []SkillStat) []string {
	var labels []string
	for _, st := range stats {
		if !st.SelfMastered && len(labels) < 2 {
			labels = append(labels, st.Label)
		}
	}
	return labels
}

func (s *Service) optionLabel(questionID, optionID string) string {
	if q, ok := s.repo.ResolveQuestion(questionID); ok {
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
