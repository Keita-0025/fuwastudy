package family_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/family"
)

func TestUpdateChildNamePrimaryAdditionalValidationAndIsolation(t *testing.T) {
	ctx := context.Background()
	clk := &fixedClock{current: time.Date(2026, 12, 20, 9, 0, 0, 0, time.UTC)}
	store := family.NewMemoryStore()
	rng := &stubRandom{}
	auth := family.NewAuthService(store, clk, rng, true)

	accA, err := auth.BootstrapAccount(ctx, "parent-a@example.com", "pass-a", "1234", "ひまり")
	if err != nil {
		t.Fatalf("bootstrap accA: %v", err)
	}

	pwHash, _ := family.HashSecret("pass-b", rng.Bytes)
	pinHash, _ := family.HashSecret("5678", rng.Bytes)
	accB := family.Account{
		ID:            "fam_other",
		Email:         "parent-b@example.com",
		PasswordHash:  pwHash,
		ParentPINHash: pinHash,
		ChildID:       "child_other_primary",
		ChildName:     "ゆうと",
		StartedAt:     clk.Now(),
	}
	if err := store.UpsertAccount(ctx, accB); err != nil {
		t.Fatalf("upsert accB: %v", err)
	}

	updatedPrimary, err := auth.UpdateChildName(ctx, accA, "  child_primary  ", "  あかり  ")
	if err != nil {
		t.Fatalf("rename primary child: %v", err)
	}
	if updatedPrimary.ID != "child_primary" || updatedPrimary.Name != "あかり" {
		t.Fatalf("unexpected updated primary: %+v", updatedPrimary)
	}

	reloadedA, ok, err := store.GetAccountByID(ctx, accA.ID)
	if err != nil || !ok || reloadedA.ChildName != "あかり" {
		t.Fatalf("expected Account.ChildName synced to あかり, got %+v ok=%v err=%v", reloadedA, ok, err)
	}

	_, devAcc, err := auth.EnsureDevSession(ctx)
	if err != nil {
		t.Fatalf("EnsureDevSession: %v", err)
	}
	if devAcc.ChildName != "あかり" {
		t.Fatalf("expected defaultAcc cache ChildName synced to あかり, got %q", devAcc.ChildName)
	}

	childA2, err := auth.CreateChild(ctx, accA, "そうた", "lavender")
	if err != nil {
		t.Fatalf("create childA2: %v", err)
	}
	maxLenName := strings.Repeat("あ", 40)
	updatedA2, err := auth.UpdateChildName(ctx, accA, childA2.ID, maxLenName)
	if err != nil {
		t.Fatalf("rename additional child with 40 runes: %v", err)
	}
	if updatedA2.Name != maxLenName {
		t.Fatalf("expected 40-rune name saved, got %q", updatedA2.Name)
	}

	reloadedA, _, _ = store.GetAccountByID(ctx, accA.ID)
	if reloadedA.ChildName != "あかり" {
		t.Fatalf("renaming additional child must not overwrite primary Account.ChildName, got %q", reloadedA.ChildName)
	}

	updatedLazyPrimary, err := auth.UpdateChildName(ctx, accB, "child_other_primary", "はると")
	if err != nil {
		t.Fatalf("rename primary before EnsureDefaultChild: %v", err)
	}
	if updatedLazyPrimary.Name != "はると" {
		t.Fatalf("expected lazy primary rename to はると, got %+v", updatedLazyPrimary)
	}
	reloadedB, _, _ := store.GetAccountByID(ctx, accB.ID)
	if reloadedB.ChildName != "はると" {
		t.Fatalf("expected accB.ChildName synced to はると, got %q", reloadedB.ChildName)
	}

	for _, tc := range []struct {
		name  string
		input string
	}{
		{"empty", ""},
		{"spaces_only", "   \t\n  "},
		{"over_40_runes", strings.Repeat("い", 41)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := auth.UpdateChildName(ctx, accA, "child_primary", tc.input); !errors.Is(err, family.ErrInvalidChildName) {
				t.Fatalf("input %q: got err=%v, want ErrInvalidChildName", tc.input, err)
			}
		})
	}

	for _, tc := range []struct {
		name    string
		childID string
	}{
		{"blank_id", "   "},
		{"missing_id", "child_does_not_exist"},
		{"cross_family_id", "child_other_primary"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := auth.UpdateChildName(ctx, accA, tc.childID, "新しい名前"); !errors.Is(err, family.ErrChildNotFound) {
				t.Fatalf("childID %q: got err=%v, want ErrChildNotFound", tc.childID, err)
			}
		})
	}

	childrenB, err := auth.ListChildren(ctx, accB)
	if err != nil || len(childrenB) != 1 || childrenB[0].Name != "はると" {
		t.Fatalf("cross-family rename attempt must not alter accB child, got %+v err=%v", childrenB, err)
	}
}
