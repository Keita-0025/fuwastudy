package curriculum_test

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Keita-0025/fuwastudy/apps/api/internal/curriculum"
)

func TestAudioClipKeySharedVectorsAndNormalization(t *testing.T) {
	vectors := []struct {
		name     string
		lang     string
		text     string
		wantNorm string
		wantKey  string
	}{
		{
			name:     "ja_sample_compact",
			lang:     "ja-JP",
			text:     "あ！ありの「あ」はどれかな？",
			wantNorm: "あ！ありの「あ」はどれかな？",
			wantKey:  "7c17ae7f876906d0",
		},
		{
			name:     "ja_sample_with_half_and_full_width_spaces",
			lang:     "ja-JP",
			text:     "  あ！ あり　の 「あ」 は\tどれ かな？ \n",
			wantNorm: "あ！ありの「あ」はどれかな？",
			wantKey:  "7c17ae7f876906d0",
		},
		{
			name:     "ja_praise",
			lang:     "ja-JP",
			text:     "すごいよ！せいかい！",
			wantNorm: "すごいよ！せいかい！",
			wantKey:  "932907eddd917315",
		},
		{
			name:     "ja_combined_preview",
			lang:     "ja-JP",
			text:     "あ！ありの「あ」はどれかな？ すごいよ！せいかい！",
			wantNorm: "あ！ありの「あ」はどれかな？すごいよ！せいかい！",
			wantKey:  "c3ecfe26f5ac3cc2",
		},
		{
			name:     "en_sample_trimmed_and_collapsed",
			lang:     "en-US",
			text:     "  A!  Apple\tstarts　with  A!  ",
			wantNorm: "A! Apple starts with A!",
			wantKey:  "72fc3fc2e71a8e67",
		},
		{
			name:     "en_praise",
			lang:     "en-US",
			text:     "Awesome! Great job!",
			wantNorm: "Awesome! Great job!",
			wantKey:  "c2836d071d41c026",
		},
		{
			name:     "empty_and_whitespace_only",
			lang:     "ja-JP",
			text:     "  \t\n　 ",
			wantNorm: "",
			wantKey:  "",
		},
	}

	for _, tc := range vectors {
		t.Run(tc.name, func(t *testing.T) {
			gotNorm := curriculum.NormalizeSpeakText(tc.lang, tc.text)
			if gotNorm != tc.wantNorm {
				t.Fatalf("NormalizeSpeakText(%q, %q) = %q, want %q", tc.lang, tc.text, gotNorm, tc.wantNorm)
			}
			gotKey := curriculum.AudioClipKey(tc.lang, tc.text)
			if gotKey != tc.wantKey {
				t.Fatalf("AudioClipKey(%q, %q) = %q, want %q", tc.lang, tc.text, gotKey, tc.wantKey)
			}
		})
	}
}

func TestFormatVoicevoxText(t *testing.T) {
	if got := curriculum.FormatVoicevoxText("あ！ ありの 「あ」 は どれかな？ すごいよ！ せいかい！"); got != "あ！ありの、あはどれかな？すごいよ！正解！" {
		t.Fatalf("unexpected voicevox text: %q", got)
	}
	if got := curriculum.FormatVoicevoxText("あめを はこに いれて 6+4 を じぶんで みつけよう！"); got != "あめをはこにいれて6たす4を自分で見つけよう！" {
		t.Fatalf("unexpected math discovery voicevox text: %q", got)
	}
	if got := curriculum.FormatVoicevoxText("   "); got != "" {
		t.Fatalf("expected empty string for whitespace, got %q", got)
	}
}

func TestExtractAudioPhrasesCoversAllSourcesAndDeduplicates(t *testing.T) {
	contentDir := filepath.Join("..", "..", "..", "..", "content")
	repo, err := curriculum.LoadFromDir(contentDir)
	if err != nil {
		t.Fatalf("LoadFromDir failed: %v", err)
	}

	phrases := curriculum.ExtractAudioPhrases(repo)
	if len(phrases) == 0 {
		t.Fatal("expected non-empty extracted phrases")
	}

	seen := make(map[string]bool, len(phrases))
	byKey := make(map[string]curriculum.AudioPhrase, len(phrases))
	scopeCounts := map[string]int{}
	for _, p := range phrases {
		id := p.Lang + ":" + p.Key
		if seen[id] {
			t.Fatalf("duplicate extracted phrase key: %s", id)
		}
		seen[id] = true
		byKey[id] = p
		if len(p.Key) != 16 {
			t.Fatalf("expected 16-char hex key, got %q for %q", p.Key, p.Text)
		}
		if p.Lang == "ja-JP" && p.VoicevoxText == "" {
			t.Fatalf("expected non-empty voicevox_text for ja-JP phrase %q", p.Text)
		}
		for _, sc := range p.Scopes {
			scopeCounts[sc]++
		}
	}

	for _, requiredScope := range []string{"static_question", "dynamic_question", "discovery", "thinking_option", "sample"} {
		if scopeCounts[requiredScope] == 0 {
			t.Fatalf("expected phrases for scope %q, got 0", requiredScope)
		}
	}

	for _, q := range repo.Questions() {
		nq := curriculum.NormalizeQuestion(q)
		if !nq.AudioOff && strings.TrimSpace(nq.SpeakText) != "" {
			id := curriculum.NormalizeAudioLang(nq.SpeakLang) + ":" + curriculum.AudioClipKey(nq.SpeakLang, nq.SpeakText)
			if _, ok := byKey[id]; !ok {
				t.Fatalf("missing static question audio phrase for %s (%q)", nq.ID, nq.SpeakText)
			}
		}
		if nq.Discovery != nil && strings.TrimSpace(nq.Discovery.Prompt) != "" {
			id := "ja-JP:" + curriculum.AudioClipKey("ja-JP", nq.Discovery.Prompt)
			if _, ok := byKey[id]; !ok {
				t.Fatalf("missing discovery prompt for %s (%q)", nq.ID, nq.Discovery.Prompt)
			}
		}
	}

	sampleKey := "ja-JP:" + curriculum.AudioClipKey("ja-JP", "あ！ありの「あ」はどれかな？ すごいよ！せいかい！")
	sample, ok := byKey[sampleKey]
	if !ok || !slices.Contains(sample.Scopes, "sample") {
		t.Fatalf("missing combined sample phrase %s", sampleKey)
	}
}
