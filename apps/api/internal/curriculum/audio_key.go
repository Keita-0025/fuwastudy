package curriculum

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"unicode"
)

type AudioPhrase struct {
	Key          string   `json:"key"`
	Lang         string   `json:"lang"`
	Text         string   `json:"text"`
	VoicevoxText string   `json:"voicevox_text"`
	Scopes       []string `json:"scopes"`
}

type fixedAudioPhrase struct {
	lang string
	text string
}

var fixedSamplePhrases = []fixedAudioPhrase{
	{lang: "ja-JP", text: "あ！ありの「あ」はどれかな？"},
	{lang: "ja-JP", text: "すごいよ！せいかい！"},
	{lang: "ja-JP", text: "あ！ありの「あ」はどれかな？ すごいよ！せいかい！"},
	{lang: "en-US", text: "A! Apple starts with A!"},
	{lang: "en-US", text: "Awesome! Great job!"},
}

var voicevoxWordReplacer = strings.NewReplacer(
	"せいかい", "正解",
	"たしざん", "足し算",
	"ひきざん", "引き算",
	"さいしょの", "最初の",
	"さいごの", "最後の",
	"まんなかの", "真ん中の",
	"おおきい", "大きい",
	"ちいさい", "小さい",
	"ふえた", "増えた",
	"へった", "減った",
	"みつけよう", "見つけよう",
	"かいてみよう", "書いてみよう",
	"きいて", "聞いて",
	"えらんで", "選んで",
	"かさねて", "重ねて",
	"ちがい", "違い",
	"ゆびで", "指で",
	"もじ", "文字",
	"こたえ", "答え",
	"とけい", "時計",
	"じぶんで", "自分で",
	"+", "たす",
	"＋", "たす",
	"-", "ひく",
	"−", "ひく",
)

func NormalizeAudioLang(lang string) string {
	trimmed := strings.ToLower(strings.TrimSpace(lang))
	if strings.HasPrefix(trimmed, "en") {
		return "en-US"
	}
	return "ja-JP"
}

func isSpeakWhitespace(r rune) bool {
	return unicode.IsSpace(r) || r == '\ufeff'
}

func NormalizeSpeakText(lang, text string) string {
	normLang := NormalizeAudioLang(lang)
	if normLang == "ja-JP" {
		var b strings.Builder
		b.Grow(len(text))
		for _, r := range text {
			if !isSpeakWhitespace(r) {
				b.WriteRune(r)
			}
		}
		return b.String()
	}

	var b strings.Builder
	b.Grow(len(text))
	inSpace := false
	wroteAny := false
	for _, r := range text {
		if isSpeakWhitespace(r) {
			inSpace = true
			continue
		}
		if inSpace && wroteAny {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		inSpace = false
		wroteAny = true
	}
	return b.String()
}

func AudioClipKey(lang, text string) string {
	normLang := NormalizeAudioLang(lang)
	normText := NormalizeSpeakText(normLang, text)
	if normText == "" {
		return ""
	}
	sum := sha256.Sum256([]byte(normLang + "\n" + normText))
	return hex.EncodeToString(sum[:8])
}

func FormatVoicevoxText(text string) string {
	s := NormalizeSpeakText("ja-JP", text)
	if s == "" {
		return ""
	}
	var b strings.Builder
	b.Grow(len(s) + 8)
	var prev rune
	for _, r := range s {
		switch r {
		case '「':
			if prev != 0 && prev != '、' && prev != '。' && prev != '！' && prev != '？' {
				b.WriteRune('、')
				prev = '、'
			}
		case '」':
			continue
		default:
			b.WriteRune(r)
			prev = r
		}
	}
	return voicevoxWordReplacer.Replace(b.String())
}

type audioPhraseKey struct {
	lang string
	key  string
}

type audioPhraseCollector struct {
	byKey map[audioPhraseKey]*AudioPhrase
}

func (c *audioPhraseCollector) add(lang, rawText, scope string) {
	normLang := NormalizeAudioLang(lang)
	normText := NormalizeSpeakText(normLang, rawText)
	if normText == "" {
		return
	}
	clipKey := AudioClipKey(normLang, normText)
	dk := audioPhraseKey{lang: normLang, key: clipKey}
	entry, ok := c.byKey[dk]
	if !ok {
		vvText := ""
		if normLang == "ja-JP" {
			vvText = FormatVoicevoxText(normText)
		}
		entry = &AudioPhrase{
			Key:          clipKey,
			Lang:         normLang,
			Text:         normText,
			VoicevoxText: vvText,
		}
		c.byKey[dk] = entry
	}
	if !slices.Contains(entry.Scopes, scope) {
		entry.Scopes = append(entry.Scopes, scope)
	}
}

func (c *audioPhraseCollector) collectQuestion(q Question, questionScope string) {
	nq := NormalizeQuestion(q)
	if !nq.AudioOff && strings.TrimSpace(nq.SpeakText) != "" {
		c.add(nq.SpeakLang, nq.SpeakText, questionScope)
	}
	if nq.Discovery != nil && strings.TrimSpace(nq.Discovery.Prompt) != "" {
		c.add("ja-JP", nq.Discovery.Prompt, "discovery")
	}
	if nq.Format == "thinking_choice" && !nq.AudioOff {
		c.collectThinkingOptions(nq.Options)
	}
}

func (c *audioPhraseCollector) collectThinkingOptions(options []QuestionOption) {
	for _, opt := range options {
		optText := opt.SpeakText
		if strings.TrimSpace(optText) == "" {
			optText = opt.Label
		}
		c.add("ja-JP", optText, "thinking_option")
	}
}

func (c *audioPhraseCollector) sorted() []AudioPhrase {
	out := make([]AudioPhrase, 0, len(c.byKey))
	for _, entry := range c.byKey {
		slices.Sort(entry.Scopes)
		out = append(out, *entry)
	}
	slices.SortFunc(out, func(a, b AudioPhrase) int {
		if a.Lang != b.Lang {
			return strings.Compare(a.Lang, b.Lang)
		}
		return strings.Compare(a.Key, b.Key)
	})
	return out
}

func ExtractAudioPhrases(repo *Repository) []AudioPhrase {
	collector := &audioPhraseCollector{
		byKey: make(map[audioPhraseKey]*AudioPhrase),
	}
	for _, q := range repo.Questions() {
		collector.collectQuestion(q, "static_question")
	}
	for _, sk := range repo.Skills() {
		for _, q := range repo.DynamicCandidates(sk.ID) {
			collector.collectQuestion(q, "dynamic_question")
		}
	}
	for _, fixed := range fixedSamplePhrases {
		collector.add(fixed.lang, fixed.text, "sample")
	}
	return collector.sorted()
}
