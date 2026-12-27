package character_test

import (
	"testing"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/character"
)

func TestDefaultCatalogAndPrivacyContract(t *testing.T) {
	cat := character.DefaultCatalog()
	if len(cat.Characters) != 3 {
		t.Fatalf("expected 3 standard characters, got %d", len(cat.Characters))
	}
	wantThemes := []string{"sky", "pink", "lavender"}
	for i, want := range wantThemes {
		if cat.Characters[i].ThemeID != want {
			t.Errorf("character[%d] theme = %s, want %s", i, cat.Characters[i].ThemeID, want)
		}
		if !character.IsValidTheme(want) {
			t.Errorf("expected theme %s to be valid", want)
		}
	}
	if character.IsValidTheme("unknown") {
		t.Error("expected unknown theme to be invalid")
	}
	if cat.CustomSkinMeta.ServerUploadAllowed {
		t.Error("custom skin must never allow server upload")
	}
	if cat.CustomSkinMeta.StorageScope != "device_indexeddb_only" {
		t.Errorf("unexpected storage_scope: %s", cat.CustomSkinMeta.StorageScope)
	}
}
