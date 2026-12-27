package family

import "time"

type Account struct {
	ID              string
	Email           string
	PasswordHash    string
	ParentPINHash   string
	ChildID         string
	ChildName       string
	Timezone        string
	DayRolloverHour int
	StartedAt       time.Time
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
	Date                string `json:"date"`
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
	Preview LineReportRecord   `json:"preview"`
	History []LineReportRecord `json:"history"`
}
