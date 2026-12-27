package family

import (
	"errors"
	"strings"
	"time"
)

const (
	LineFrequencyDaily    = "daily"
	LineFrequencyWeekdays = "weekdays"
	LineFrequencyWeekly   = "weekly"
	LineFrequencyOff      = "off"

	LineTriggerManual    = "manual"
	LineTriggerScheduled = "scheduled"
)

var (
	ErrInvalidLineReportFrequency = errors.New("LINE配信頻度の指定が正しくありません（daily / weekdays / weekly / off）")
	ErrDuplicateScheduledReport   = errors.New("当日の定期LINEレポートはすでに送信済みです")
)

func IsValidLineReportFrequency(freq string) bool {
	switch strings.TrimSpace(freq) {
	case LineFrequencyDaily, LineFrequencyWeekdays, LineFrequencyWeekly, LineFrequencyOff:
		return true
	default:
		return false
	}
}

type Account struct {
	ID                  string
	Email               string
	PasswordHash        string
	ParentPINHash       string
	ChildID             string
	ChildName           string
	Timezone            string
	DayRolloverHour     int
	LineReportFrequency string
	StartedAt           time.Time
}

func (a Account) EffectiveTimezone() string {
	if a.Timezone == "" {
		return DefaultTimezone
	}
	return a.Timezone
}

func (a Account) EffectiveDayRolloverHour() int {
	if a.Timezone == "" && a.DayRolloverHour == 0 {
		return DefaultDayRolloverHour
	}
	if a.DayRolloverHour < 0 || a.DayRolloverHour > 23 {
		return DefaultDayRolloverHour
	}
	return a.DayRolloverHour
}

func (a Account) EffectiveLineReportFrequency() string {
	freq := strings.TrimSpace(a.LineReportFrequency)
	if IsValidLineReportFrequency(freq) {
		return freq
	}
	return LineFrequencyDaily
}

type ChildProfile struct {
	ID        string    `json:"id"`
	FamilyID  string    `json:"family_id"`
	Name      string    `json:"name"`
	ThemeID   string    `json:"theme_id"`
	StartedAt time.Time `json:"started_at"`
	CreatedAt time.Time `json:"created_at"`
}

type Session struct {
	TokenHash           string
	FamilyID            string
	ActiveChildID       string
	ParentUnlockedUntil *time.Time
	ExpiresAt           time.Time
}

type AuthSessionView struct {
	Authenticated   bool           `json:"authenticated"`
	ParentUnlocked  bool           `json:"parent_unlocked"`
	ChildID         string         `json:"child_id"`
	ChildName       string         `json:"child_name"`
	ActiveChildID   string         `json:"active_child_id"`
	Timezone        string         `json:"timezone"`
	DayRolloverHour int            `json:"day_rollover_hour"`
	Children        []ChildProfile `json:"children"`
	FamilyEmail     string         `json:"family_email"`
	DevMode         bool           `json:"dev_mode"`
}

type LineReportRecord struct {
	ID                  string `json:"id"`
	FamilyID            string `json:"-"`
	ChildID             string `json:"child_id"`
	Date                string `json:"date"`
	TriggerSource       string `json:"trigger_source"`
	RetryKey            string `json:"-"`
	DeliveryMode        string `json:"delivery_mode"`
	Status              string `json:"status"`
	Highlights          string `json:"highlights"`
	BestHandwritingURL  string `json:"best_handwriting_url"`
	BestHandwritingChar string `json:"best_handwriting_char"`
	TryingNow           string `json:"trying_now"`
	ParentURL           string `json:"parent_url"`
	MessageText         string `json:"message_text"`
	CreatedAt           string `json:"created_at"`
}

type LineReportPreviewResponse struct {
	Frequency string             `json:"frequency"`
	Preview   LineReportRecord   `json:"preview"`
	History   []LineReportRecord `json:"history"`
}

type DailyJobResult struct {
	SentCount             int               `json:"sent_count"`
	SkippedFrequencyCount int               `json:"skipped_frequency_count"`
	SkippedDuplicateCount int               `json:"skipped_duplicate_count"`
	FailedCount           int               `json:"failed_count"`
	LastReport            *LineReportRecord `json:"last_report,omitempty"`
}
