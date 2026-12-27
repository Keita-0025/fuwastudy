package family

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/analytics"
)

var jstLoc = time.FixedZone("Asia/Tokyo", 9*60*60)

const presignedHandwritingTTL = 30 * time.Minute

type SummaryReader interface {
	BuildDailyPositiveSummaryForDay(ctx context.Context, childID, targetDay string, dayOf func(time.Time) string) (analytics.DailyPositiveSummary, error)
}

type Notifier interface {
	PushMessage(ctx context.Context, text string, imageURL string, retryKey string) (deliveryMode string, status string, err error)
	Mode() string
}

type AssetPresigner interface {
	PresignGet(ctx context.Context, key string, ttl time.Duration) (string, error)
}

type IDGenerator interface {
	NewID(prefix string) string
}

type ReportService struct {
	store         Store
	summaryReader SummaryReader
	notifier      Notifier
	presigner     AssetPresigner
	clock         Clock
	ids           IDGenerator
	publicBaseURL string
}

func NewReportService(
	store Store,
	summaryReader SummaryReader,
	notifier Notifier,
	presigner AssetPresigner,
	clock Clock,
	ids IDGenerator,
	publicBaseURL string,
) *ReportService {
	return &ReportService{
		store:         store,
		summaryReader: summaryReader,
		notifier:      notifier,
		presigner:     presigner,
		clock:         clock,
		ids:           ids,
		publicBaseURL: strings.TrimRight(publicBaseURL, "/"),
	}
}

func ShouldSendScheduledReport(frequency, reportDate string) bool {
	parsed, err := time.Parse("2006-01-02", reportDate)
	if err != nil {
		return false
	}
	wd := parsed.Weekday()
	switch strings.TrimSpace(frequency) {
	case LineFrequencyOff:
		return false
	case LineFrequencyWeekdays:
		return wd >= time.Monday && wd <= time.Friday
	case LineFrequencyWeekly:
		return wd == time.Sunday
	case LineFrequencyDaily, "":
		return true
	default:
		return true
	}
}

func ScheduledRetryKey(familyID, childID, reportDate string) string {
	return deterministicUUIDv4("fuwastudy:line-report:scheduled:" + familyID + ":" + childID + ":" + reportDate)
}

func deterministicUUIDv4(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	var b [16]byte
	copy(b[:], sum[:16])
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func (s *ReportService) UpdateLineReportFrequency(ctx context.Context, familyID, frequency string) (string, error) {
	freq := strings.TrimSpace(frequency)
	if !IsValidLineReportFrequency(freq) {
		return "", ErrInvalidLineReportFrequency
	}
	if err := s.store.UpdateLineReportFrequency(ctx, familyID, freq); err != nil {
		return "", err
	}
	return freq, nil
}

func (s *ReportService) BuildPreview(ctx context.Context, acc Account) (LineReportRecord, error) {
	return s.BuildPreviewForChild(ctx, acc, ChildProfile{
		ID:       acc.ChildID,
		FamilyID: acc.ID,
		Name:     acc.ChildName,
	})
}

func (s *ReportService) BuildPreviewForChild(ctx context.Context, acc Account, child ChildProfile) (LineReportRecord, error) {
	return s.buildPreviewForChildAt(ctx, acc, child, s.clock.Now())
}

func (s *ReportService) buildPreviewForChildAt(ctx context.Context, acc Account, child ChildProfile, rawNow time.Time) (LineReportRecord, error) {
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
		ChildID:             child.ID,
		Date:                reportDate,
		TriggerSource:       LineTriggerManual,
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
	return s.sendReportForChildAt(ctx, acc, child, s.clock.Now(), LineTriggerManual, "")
}

func (s *ReportService) prepareReportRecord(
	ctx context.Context,
	acc Account,
	child ChildProfile,
	rawNow time.Time,
	triggerSource string,
	retryKey string,
) (LineReportRecord, error) {
	if triggerSource == LineTriggerScheduled && retryKey != "" {
		reportDate := LearningDayOrDefault(rawNow, acc.EffectiveTimezone(), acc.EffectiveDayRolloverHour())
		prev, found, err := s.store.FindLatestScheduledLineReport(ctx, acc.ID, child.ID, reportDate, retryKey)
		if err != nil {
			return LineReportRecord{}, err
		}
		if found {
			if isDeliveredScheduledStatus(prev.Status) {
				return prev, ErrDuplicateScheduledReport
			}
			return prev, nil
		}
	}

	rec, err := s.buildPreviewForChildAt(ctx, acc, child, rawNow)
	if err != nil {
		return LineReportRecord{}, err
	}
	rec.TriggerSource = triggerSource
	if retryKey == "" {
		retryKey = deterministicUUIDv4("fuwastudy:line-report:manual:" + rec.ID)
	}
	rec.RetryKey = retryKey

	if triggerSource == LineTriggerScheduled {
		rec.Status = "pending"
		if err := s.store.SaveLineReport(ctx, rec); err != nil {
			return LineReportRecord{}, err
		}
	}
	return rec, nil
}

func (s *ReportService) sendReportForChildAt(
	ctx context.Context,
	acc Account,
	child ChildProfile,
	rawNow time.Time,
	triggerSource string,
	retryKey string,
) (LineReportRecord, error) {
	rec, err := s.prepareReportRecord(ctx, acc, child, rawNow, triggerSource, retryKey)
	if err != nil {
		return rec, err
	}

	imgURL := s.resolveDeliveryImageURL(ctx, rec.BestHandwritingURL)
	mode, status, err := s.notifier.PushMessage(ctx, rec.MessageText, imgURL, rec.RetryKey)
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

func (s *ReportService) resolveDeliveryImageURL(ctx context.Context, rawURL string) string {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return ""
	}
	const assetPrefix = "/api/v1/assets/"
	if strings.HasPrefix(trimmed, assetPrefix) {
		if s.presigner == nil {
			return ""
		}
		key := strings.TrimPrefix(trimmed, assetPrefix)
		signed, err := s.presigner.PresignGet(ctx, key, presignedHandwritingTTL)
		if err != nil {
			return ""
		}
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(signed)), "https://") {
			return strings.TrimSpace(signed)
		}
		return ""
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "https://") {
		return trimmed
	}
	return ""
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
	return LineReportPreviewResponse{
		Frequency: acc.EffectiveLineReportFrequency(),
		Preview:   preview,
		History:   history,
	}, nil
}

func (s *ReportService) RunDailyJob(ctx context.Context) (DailyJobResult, error) {
	accounts, err := s.store.ListAccounts(ctx)
	if err != nil {
		return DailyJobResult{}, err
	}
	runNow := s.clock.Now()
	var result DailyJobResult
	var errs []error
	for _, acc := range accounts {
		children, err := s.store.ListChildren(ctx, acc.ID)
		if err != nil {
			result.FailedCount++
			errs = append(errs, err)
			continue
		}
		if len(children) == 0 {
			children = []ChildProfile{{ID: acc.ChildID, FamilyID: acc.ID, Name: acc.ChildName}}
		}
		reportDate := LearningDayOrDefault(runNow, acc.EffectiveTimezone(), acc.EffectiveDayRolloverHour())
		if !ShouldSendScheduledReport(acc.EffectiveLineReportFrequency(), reportDate) {
			result.SkippedFrequencyCount += len(children)
			continue
		}
		for _, child := range children {
			if err := s.runScheduledForChild(ctx, acc, child, runNow, reportDate, &result); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return result, errors.Join(errs...)
}

func (s *ReportService) runScheduledForChild(
	ctx context.Context,
	acc Account,
	child ChildProfile,
	runNow time.Time,
	reportDate string,
	result *DailyJobResult,
) error {
	exists, err := s.store.HasScheduledLineReport(ctx, acc.ID, child.ID, reportDate)
	if err != nil {
		result.FailedCount++
		return err
	}
	if exists {
		result.SkippedDuplicateCount++
		return nil
	}
	retryKey := ScheduledRetryKey(acc.ID, child.ID, reportDate)
	rec, err := s.sendReportForChildAt(ctx, acc, child, runNow, LineTriggerScheduled, retryKey)
	if errors.Is(err, ErrDuplicateScheduledReport) {
		result.SkippedDuplicateCount++
		return nil
	}
	if err != nil {
		result.FailedCount++
		return err
	}
	result.SentCount++
	recCopy := rec
	result.LastReport = &recCopy
	return nil
}
