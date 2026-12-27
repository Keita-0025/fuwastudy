package family

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/analytics"
)

var jstLoc = time.FixedZone("Asia/Tokyo", 9*60*60)

type SummaryReader interface {
	BuildDailyPositiveSummaryForDay(ctx context.Context, childID, targetDay string, dayOf func(time.Time) string) (analytics.DailyPositiveSummary, error)
}

type Notifier interface {
	PushMessage(ctx context.Context, text string, imageURL string) (deliveryMode string, status string, err error)
	Mode() string
}

type IDGenerator interface {
	NewID(prefix string) string
}

type ReportService struct {
	store         Store
	summaryReader SummaryReader
	notifier      Notifier
	clock         Clock
	ids           IDGenerator
	publicBaseURL string
}

func NewReportService(store Store, summaryReader SummaryReader, notifier Notifier, clock Clock, ids IDGenerator, publicBaseURL string) *ReportService {
	return &ReportService{
		store:         store,
		summaryReader: summaryReader,
		notifier:      notifier,
		clock:         clock,
		ids:           ids,
		publicBaseURL: strings.TrimRight(publicBaseURL, "/"),
	}
}

func (s *ReportService) BuildPreview(ctx context.Context, acc Account) (LineReportRecord, error) {
	return s.BuildPreviewForChild(ctx, acc, ChildProfile{
		ID:       acc.ChildID,
		FamilyID: acc.ID,
		Name:     acc.ChildName,
	})
}

func (s *ReportService) BuildPreviewForChild(ctx context.Context, acc Account, child ChildProfile) (LineReportRecord, error) {
	rawNow := s.clock.Now()
	tz := acc.EffectiveTimezone()
	rollover := acc.EffectiveDayRolloverHour()
	reportDate := LearningDayOrDefault(rawNow, tz, rollover)
	loc, err := loadTimezone(tz)
	if err != nil {
		loc = jstLoc
	}
	now := rawNow.In(loc)

	summary, err := s.summaryReader.BuildDailyPositiveSummaryForDay(ctx, child.ID, reportDate, func(t time.Time) string {
		return LearningDayOrDefault(t, tz, rollover)
	})
	if err != nil {
		return LineReportRecord{}, err
	}

	var highlightParts []string
	if summary.TodayAttempts > 0 {
		highlightParts = append(highlightParts, fmt.Sprintf("きょうは %dもん チャレンジしました！", summary.TodayAttempts))
	} else {
		highlightParts = append(highlightParts, "まいにち コツコツ ふわスタで あそんでいます！")
	}
	if len(summary.NewlyClearedLabels) > 0 {
		limit := min(4, len(summary.NewlyClearedLabels))
		highlightParts = append(highlightParts, "あたらしく できたよ: "+strings.Join(summary.NewlyClearedLabels[:limit], "・"))
	}
	if len(summary.RevengeLabels) > 0 {
		highlightParts = append(highlightParts, "リベンジせいこう👑: "+strings.Join(summary.RevengeLabels, "・"))
	}
	highlights := strings.Join(highlightParts, " ")

	trying := "つぎの おうかんチャレンジに むけて わくわく ちょうせんちゅう！"
	if summary.TopConfusionHint != "" {
		trying = summary.TopConfusionHint
	} else if len(summary.TryingSkillLabels) > 0 {
		trying = strings.Join(summary.TryingSkillLabels, "・") + " を あと一歩で マスターできそうです！"
	}

	parentURL := s.publicBaseURL + "/?parent=1"

	handwritingLine := "✍️ きょうの手書き：つぎの ひらがな書きをお楽しみに！"
	if summary.BestHandwritingChr != "" {
		handwritingLine = fmt.Sprintf("✍️ きょういちばん上手な手書き：「%s」を のびのび書けました！", summary.BestHandwritingChr)
	}

	messageText := strings.Join([]string{
		fmt.Sprintf("【ふわスタ きょうの %s レポート】", child.Name),
		"🌟 きょうのがんばり",
		highlights,
		"",
		handwritingLine,
		"",
		"🔍 いま挑戦中（あと一歩）",
		trying,
		"",
		"▶ パパ・ママ専用くわしい分析",
		parentURL,
	}, "\n")

	return LineReportRecord{
		ID:                  s.ids.NewID("rep"),
		FamilyID:            acc.ID,
		Date:                reportDate,
		DeliveryMode:        s.notifier.Mode(),
		Status:              "preview",
		Highlights:          highlights,
		BestHandwritingURL:  summary.BestHandwritingURL,
		BestHandwritingChar: summary.BestHandwritingChr,
		TryingNow:           trying,
		ParentURL:           parentURL,
		MessageText:         messageText,
		CreatedAt:           now.Format(time.RFC3339),
	}, nil
}

func (s *ReportService) SendDailyReport(ctx context.Context, acc Account) (LineReportRecord, error) {
	return s.SendDailyReportForChild(ctx, acc, ChildProfile{
		ID:       acc.ChildID,
		FamilyID: acc.ID,
		Name:     acc.ChildName,
	})
}

func (s *ReportService) SendDailyReportForChild(ctx context.Context, acc Account, child ChildProfile) (LineReportRecord, error) {
	rec, err := s.BuildPreviewForChild(ctx, acc, child)
	if err != nil {
		return LineReportRecord{}, err
	}
	imgURL := ""
	if strings.HasPrefix(rec.BestHandwritingURL, "https://") {
		imgURL = rec.BestHandwritingURL
	}
	mode, status, err := s.notifier.PushMessage(ctx, rec.MessageText, imgURL)
	rec.DeliveryMode = mode
	rec.Status = status
	if err != nil {
		rec.Status = "failed"
		_ = s.store.SaveLineReport(ctx, rec)
		return rec, err
	}
	if saveErr := s.store.SaveLineReport(ctx, rec); saveErr != nil {
		return rec, saveErr
	}
	return rec, nil
}

func (s *ReportService) GetPreviewAndHistory(ctx context.Context, acc Account) (LineReportPreviewResponse, error) {
	return s.GetPreviewAndHistoryForChild(ctx, acc, ChildProfile{
		ID:       acc.ChildID,
		FamilyID: acc.ID,
		Name:     acc.ChildName,
	})
}

func (s *ReportService) GetPreviewAndHistoryForChild(ctx context.Context, acc Account, child ChildProfile) (LineReportPreviewResponse, error) {
	preview, err := s.BuildPreviewForChild(ctx, acc, child)
	if err != nil {
		return LineReportPreviewResponse{}, err
	}
	history, err := s.store.ListLineReports(ctx, acc.ID)
	if err != nil {
		return LineReportPreviewResponse{}, err
	}
	if history == nil {
		history = []LineReportRecord{}
	}
	return LineReportPreviewResponse{Preview: preview, History: history}, nil
}

func (s *ReportService) RunDailyJob(ctx context.Context) (LineReportRecord, error) {
	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		return LineReportRecord{}, err
	}
	var last LineReportRecord
	var errs []error
	for _, acc := range accounts {
		children, err := s.store.ListChildren(ctx, acc.ID)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if len(children) == 0 {
			children = []ChildProfile{{ID: acc.ChildID, FamilyID: acc.ID, Name: acc.ChildName}}
		}
		for _, child := range children {
			rec, err := s.SendDailyReportForChild(ctx, acc, child)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			last = rec
		}
	}
	return last, errors.Join(errs...)
}
