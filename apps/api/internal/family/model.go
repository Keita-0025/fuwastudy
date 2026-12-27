package family

import "time"

type Account struct {
	ID            string
	Email         string
	PasswordHash  string
	ParentPINHash string
	ChildID       string
	ChildName     string
	StartedAt     time.Time
}

type Session struct {
	TokenHash           string
	FamilyID            string
	ParentUnlockedUntil *time.Time
	ExpiresAt           time.Time
}

type AuthSessionView struct {
	Authenticated  bool   `json:"authenticated"`
	ParentUnlocked bool   `json:"parent_unlocked"`
	ChildID        string `json:"child_id"`
	ChildName      string `json:"child_name"`
	FamilyEmail    string `json:"family_email"`
	DevMode        bool   `json:"dev_mode"`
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
