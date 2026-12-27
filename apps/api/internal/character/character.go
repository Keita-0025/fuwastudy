package character

type Spec struct {
	ID          string   `json:"id"`
	ThemeID     string   `json:"theme_id"`
	Name        string   `json:"name"`
	Subtitle    string   `json:"subtitle"`
	ImageURL    string   `json:"image_url"`
	AccentColor string   `json:"accent_color"`
	VoicePreset string   `json:"voice_preset"`
	Expressions []string `json:"expressions"`
}

type CustomSkinMeta struct {
	StorageScope        string   `json:"storage_scope"`
	ServerUploadAllowed bool     `json:"server_upload_allowed"`
	MaxSizeBytes        int64    `json:"max_size_bytes"`
	AcceptedMimeTypes   []string `json:"accepted_mime_types"`
	AnchorSlots         []string `json:"anchor_slots"`
}

type Catalog struct {
	Characters     []Spec         `json:"characters"`
	CustomSkinMeta CustomSkinMeta `json:"custom_skin_meta"`
}

func DefaultCatalog() Catalog {
	return Catalog{
		Characters: []Spec{
			{
				ID:          "char_sky",
				ThemeID:     "sky",
				Name:        "ふわもこ",
				Subtitle:    "そらいろの くもわんこ",
				ImageURL:    "/mascots/mascot-sky.jpg",
				AccentColor: "#56b4ff",
				VoicePreset: "ja_cute_sky",
				Expressions: []string{"idle", "happy", "cheer", "thinking"},
			},
			{
				ID:          "char_pink",
				ThemeID:     "pink",
				Name:        "マカロン",
				Subtitle:    "いちごミルクの うさぎ",
				ImageURL:    "/mascots/mascot-pink.jpg",
				AccentColor: "#ff6b9d",
				VoicePreset: "ja_cute_pink",
				Expressions: []string{"idle", "happy", "cheer", "thinking"},
			},
			{
				ID:          "char_lavender",
				ThemeID:     "lavender",
				Name:        "ラベンダー",
				Subtitle:    "ちょいクールな こあくまねこ",
				ImageURL:    "/mascots/mascot-lavender.jpg",
				AccentColor: "#9f7aea",
				VoicePreset: "ja_cute_lavender",
				Expressions: []string{"idle", "happy", "cheer", "thinking"},
			},
		},
		CustomSkinMeta: CustomSkinMeta{
			StorageScope:        "device_indexeddb_only",
			ServerUploadAllowed: false,
			MaxSizeBytes:        5 * 1024 * 1024,
			AcceptedMimeTypes:   []string{"image/png", "image/jpeg", "image/webp"},
			AnchorSlots:         []string{"head", "face", "hand", "back"},
		},
	}
}

func IsValidTheme(themeID string) bool {
	switch themeID {
	case "sky", "pink", "lavender":
		return true
	default:
		return false
	}
}
