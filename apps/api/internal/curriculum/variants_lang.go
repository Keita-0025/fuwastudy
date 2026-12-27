package curriculum

import (
	"fmt"
	"strconv"
)

type wordPictureClue struct {
	Word  string
	Emoji string
}

var japaneseAltClues = map[string][]wordPictureClue{
	"あ": {{Word: "あり", Emoji: "🐜"}, {Word: "あめ", Emoji: "🍬"}},
	"い": {{Word: "いぬ", Emoji: "🐶"}, {Word: "いちご", Emoji: "🍓"}},
	"う": {{Word: "うさぎ", Emoji: "🐰"}, {Word: "うみ", Emoji: "🌊"}},
	"え": {{Word: "えび", Emoji: "🦐"}, {Word: "えんぴつ", Emoji: "✏️"}},
	"お": {{Word: "おにぎり", Emoji: "🍙"}, {Word: "おほしさま", Emoji: "⭐"}},
	"か": {{Word: "かめ", Emoji: "🐢"}, {Word: "かさ", Emoji: "☂️"}},
	"き": {{Word: "きりん", Emoji: "🦒"}, {Word: "きのこ", Emoji: "🍄"}},
	"く": {{Word: "くま", Emoji: "🐻"}, {Word: "くるま", Emoji: "🚗"}},
	"け": {{Word: "けーき", Emoji: "🍰"}, {Word: "けいと", Emoji: "🧶"}},
	"こ": {{Word: "こあら", Emoji: "🐨"}, {Word: "こま", Emoji: "🪀"}},
	"さ": {{Word: "さかな", Emoji: "🐟"}, {Word: "さくら", Emoji: "🌸"}},
	"し": {{Word: "しか", Emoji: "🦌"}, {Word: "しま", Emoji: "🏝️"}},
	"す": {{Word: "すいか", Emoji: "🍉"}, {Word: "すし", Emoji: "🍣"}},
	"せ": {{Word: "せみ", Emoji: "🪲"}, {Word: "せーたー", Emoji: "🧥"}},
	"そ": {{Word: "そら", Emoji: "☁️"}, {Word: "そふと", Emoji: "🍦"}},
	"た": {{Word: "たこ", Emoji: "🐙"}, {Word: "たまご", Emoji: "🥚"}},
	"ち": {{Word: "ちゅーりっぷ", Emoji: "🌷"}, {Word: "ちーず", Emoji: "🧀"}},
	"つ": {{Word: "つき", Emoji: "🌙"}, {Word: "つみき", Emoji: "🧱"}},
	"て": {{Word: "てんと", Emoji: "⛺"}, {Word: "てがみ", Emoji: "💌"}},
	"と": {{Word: "とり", Emoji: "🐦"}, {Word: "とまと", Emoji: "🍅"}},
	"な": {{Word: "なす", Emoji: "🍆"}, {Word: "なみ", Emoji: "🌊"}},
	"に": {{Word: "にじ", Emoji: "🌈"}, {Word: "にわとり", Emoji: "🐔"}},
	"ぬ": {{Word: "ぬいぐるみ", Emoji: "🧸"}, {Word: "ぬりえ", Emoji: "🖍️"}},
	"ね": {{Word: "ねこ", Emoji: "🐱"}, {Word: "ねずみ", Emoji: "🐭"}},
	"の": {{Word: "のーと", Emoji: "📓"}, {Word: "のりまき", Emoji: "🍙"}},
	"は": {{Word: "はな", Emoji: "🌼"}, {Word: "はち", Emoji: "🐝"}},
	"ひ": {{Word: "ひよこ", Emoji: "🐥"}, {Word: "ひまわり", Emoji: "🌻"}},
	"ふ": {{Word: "ふうせん", Emoji: "🎈"}, {Word: "ふね", Emoji: "⛵"}},
	"へ": {{Word: "へび", Emoji: "🐍"}, {Word: "へり", Emoji: "🚁"}},
	"ほ": {{Word: "ほし", Emoji: "⭐"}, {Word: "ほん", Emoji: "📖"}},
	"ま": {{Word: "まくら", Emoji: "🛏️"}, {Word: "まめ", Emoji: "🫛"}},
	"み": {{Word: "みかん", Emoji: "🍊"}, {Word: "みつばち", Emoji: "🐝"}},
	"む": {{Word: "むし", Emoji: "🐞"}, {Word: "むぎわら", Emoji: "👒"}},
	"め": {{Word: "めがね", Emoji: "👓"}, {Word: "めろん", Emoji: "🍈"}},
	"も": {{Word: "もも", Emoji: "🍑"}, {Word: "もり", Emoji: "🌲"}},
	"や": {{Word: "やま", Emoji: "⛰️"}, {Word: "やぎ", Emoji: "🐐"}},
	"ゆ": {{Word: "ゆき", Emoji: "❄️"}, {Word: "ゆびわ", Emoji: "💍"}},
	"よ": {{Word: "よっと", Emoji: "⛵"}, {Word: "よる", Emoji: "🌃"}},
	"ら": {{Word: "らいおん", Emoji: "🦁"}, {Word: "らっぱ", Emoji: "🎺"}},
	"り": {{Word: "りんご", Emoji: "🍎"}, {Word: "りす", Emoji: "🐿️"}},
	"る": {{Word: "るーぺ", Emoji: "🔎"}, {Word: "るびー", Emoji: "💎"}},
	"れ": {{Word: "れもん", Emoji: "🍋"}, {Word: "れいん", Emoji: "🌧️"}},
	"ろ": {{Word: "ろけっと", Emoji: "🚀"}, {Word: "ろーそく", Emoji: "🕯️"}},
	"わ": {{Word: "わに", Emoji: "🐊"}, {Word: "わっふる", Emoji: "🧇"}},
	"を": {{Word: "りんご を もつ", Emoji: "🍎"}, {Word: "みず を のむ", Emoji: "🥛"}},
	"ん": {{Word: "ぱん", Emoji: "🍞"}, {Word: "みかん", Emoji: "🍊"}},
}

var englishAltClues = map[string][]wordPictureClue{
	"A": {{Word: "Ant", Emoji: "🐜"}, {Word: "Airplane", Emoji: "✈️"}},
	"B": {{Word: "Banana", Emoji: "🍌"}, {Word: "Balloon", Emoji: "🎈"}},
	"C": {{Word: "Cat", Emoji: "🐱"}, {Word: "Cake", Emoji: "🍰"}},
	"D": {{Word: "Dog", Emoji: "🐶"}, {Word: "Duck", Emoji: "🦆"}},
	"E": {{Word: "Elephant", Emoji: "🐘"}, {Word: "Egg", Emoji: "🥚"}},
	"F": {{Word: "Fish", Emoji: "🐟"}, {Word: "Frog", Emoji: "🐸"}},
	"G": {{Word: "Grape", Emoji: "🍇"}, {Word: "Giraffe", Emoji: "🦒"}},
	"H": {{Word: "Hat", Emoji: "👒"}, {Word: "Heart", Emoji: "💖"}},
	"I": {{Word: "Ice cream", Emoji: "🍦"}, {Word: "Island", Emoji: "🏝️"}},
	"J": {{Word: "Juice", Emoji: "🧃"}, {Word: "Jellyfish", Emoji: "🪼"}},
	"K": {{Word: "Koala", Emoji: "🐨"}, {Word: "Key", Emoji: "🔑"}},
	"L": {{Word: "Lion", Emoji: "🦁"}, {Word: "Lemon", Emoji: "🍋"}},
	"M": {{Word: "Moon", Emoji: "🌙"}, {Word: "Monkey", Emoji: "🐵"}},
	"N": {{Word: "Nut", Emoji: "🥜"}, {Word: "Notebook", Emoji: "📓"}},
	"O": {{Word: "Orange", Emoji: "🍊"}, {Word: "Octopus", Emoji: "🐙"}},
	"P": {{Word: "Panda", Emoji: "🐼"}, {Word: "Peach", Emoji: "🍑"}},
	"Q": {{Word: "Queen", Emoji: "👑"}, {Word: "Quill", Emoji: "🪶"}},
	"R": {{Word: "Rabbit", Emoji: "🐰"}, {Word: "Rainbow", Emoji: "🌈"}},
	"S": {{Word: "Star", Emoji: "⭐"}, {Word: "Sun", Emoji: "☀️"}},
	"T": {{Word: "Turtle", Emoji: "🐢"}, {Word: "Tiger", Emoji: "🐯"}},
	"U": {{Word: "Umbrella", Emoji: "☂️"}, {Word: "Unicorn", Emoji: "🦄"}},
	"V": {{Word: "Violin", Emoji: "🎻"}, {Word: "Volcano", Emoji: "🌋"}},
	"W": {{Word: "Whale", Emoji: "🐳"}, {Word: "Watermelon", Emoji: "🍉"}},
	"X": {{Word: "Xylophone", Emoji: "🎵"}, {Word: "X-ray", Emoji: "🩻"}},
	"Y": {{Word: "Yacht", Emoji: "⛵"}, {Word: "Yarn", Emoji: "🧶"}},
	"Z": {{Word: "Zebra", Emoji: "🦓"}, {Word: "Zipper", Emoji: "🤐"}},
}

func (r *Repository) japaneseDynamicCandidates(sk Skill) []Question {
	out := make([]Question, 0, 8)
	for v := 0; v < 3; v++ {
		if q, ok := r.buildJapaneseDynamic(sk, "listen", v); ok {
			out = append(out, q)
		}
	}
	for v := 0; v < 2; v++ {
		if q, ok := r.buildJapaneseDynamic(sk, "picture", v); ok {
			out = append(out, q)
		}
	}
	if q, ok := r.buildJapaneseDynamic(sk, "write", 0); ok {
		out = append(out, q)
	}
	return out
}

func (r *Repository) decodeJapaneseDynamic(sk Skill, params []string) (Question, bool) {
	if len(params) != 2 {
		return Question{}, false
	}
	variant, err := strconv.Atoi(params[1])
	if err != nil {
		return Question{}, false
	}
	return r.buildJapaneseDynamic(sk, params[0], variant)
}

func (r *Repository) buildJapaneseDynamic(sk Skill, angle string, variant int) (Question, bool) {
	if sk.TargetChar == "" || variant < 0 || variant > 5 {
		return Question{}, false
	}
	baseListen, baseWrite := r.findSkillBaseQuestions(sk.ID)
	switch angle {
	case "write":
		if variant != 0 || baseWrite.ID == "" {
			return Question{}, false
		}
		q := baseWrite
		q.ID = fmt.Sprintf("dyn:japanese:%s:write:0", sk.ID)
		q.HandwritingGuide = "blank"
		q.Prompt = fmt.Sprintf("「%s」を おもいだして しろかみに かいてみよう！", sk.TargetChar)
		return NormalizeQuestion(q), true
	case "listen":
		if baseListen.ID == "" {
			return Question{}, false
		}
		opts := r.buildCharOptions(sk, requiredHiragana46, variant)
		q := baseListen
		q.ID = fmt.Sprintf("dyn:japanese:%s:listen:%d", sk.ID, variant)
		q.Options = opts
		q.AnswerID = "opt_" + sk.TargetChar
		return NormalizeQuestion(q), true
	case "picture":
		if baseListen.ID == "" {
			return Question{}, false
		}
		clues := japaneseAltClues[sk.TargetChar]
		if len(clues) == 0 || variant >= len(clues) {
			return Question{}, false
		}
		clue := clues[variant]
		prompt := fmt.Sprintf("えを みてね！「%s」の さいしょの もじは どれ？", clue.Word)
		speak := fmt.Sprintf("%s。%s の さいしょの もじは どれかな？", clue.Word, clue.Word)
		switch sk.TargetChar {
		case "ん":
			prompt = fmt.Sprintf("えを みてね！「%s」の さいごの もじは どれ？", clue.Word)
			speak = fmt.Sprintf("%s。%s の さいごの もじは どれかな？", clue.Word, clue.Word)
		case "を":
			prompt = fmt.Sprintf("「%s」の まんなかの もじは どれ？", clue.Word)
			speak = fmt.Sprintf("%s の まんなかの もじは どれかな？", clue.Word)
		}
		q := baseListen
		q.ID = fmt.Sprintf("dyn:japanese:%s:picture:%d", sk.ID, variant)
		q.Format = "choice"
		q.Prompt = prompt
		q.SpeakText = speak
		q.AudioURL = ""
		q.VisualEmoji = clue.Emoji
		q.Options = r.buildCharOptions(sk, requiredHiragana46, variant+2)
		q.AnswerID = "opt_" + sk.TargetChar
		return NormalizeQuestion(q), true
	default:
		return Question{}, false
	}
}

func (r *Repository) englishDynamicCandidates(sk Skill) []Question {
	out := make([]Question, 0, 5)
	for v := 0; v < 3; v++ {
		if q, ok := r.buildEnglishDynamic(sk, "phonics", v); ok {
			out = append(out, q)
		}
	}
	for v := 0; v < 2; v++ {
		if q, ok := r.buildEnglishDynamic(sk, "picture", v); ok {
			out = append(out, q)
		}
	}
	return out
}

func (r *Repository) decodeEnglishDynamic(sk Skill, params []string) (Question, bool) {
	if len(params) != 2 {
		return Question{}, false
	}
	variant, err := strconv.Atoi(params[1])
	if err != nil {
		return Question{}, false
	}
	return r.buildEnglishDynamic(sk, params[0], variant)
}

func (r *Repository) buildEnglishDynamic(sk Skill, angle string, variant int) (Question, bool) {
	if sk.TargetChar == "" || variant < 0 || variant > 5 {
		return Question{}, false
	}
	baseListen, _ := r.findSkillBaseQuestions(sk.ID)
	if baseListen.ID == "" {
		return Question{}, false
	}
	switch angle {
	case "phonics":
		q := baseListen
		q.ID = fmt.Sprintf("dyn:english:%s:phonics:%d", sk.ID, variant)
		q.Options = r.buildCharOptions(sk, requiredEnglish26, variant)
		q.AnswerID = "opt_" + sk.TargetChar
		return NormalizeQuestion(q), true
	case "picture":
		clues := englishAltClues[sk.TargetChar]
		if len(clues) == 0 || variant >= len(clues) {
			return Question{}, false
		}
		clue := clues[variant]
		q := baseListen
		q.ID = fmt.Sprintf("dyn:english:%s:picture:%d", sk.ID, variant)
		q.Format = "choice"
		q.Prompt = fmt.Sprintf("%s（%s）の さいしょの アルファベットは どれ？", clue.Emoji, clue.Word)
		q.SpeakText = fmt.Sprintf("%s! Which letter starts %s?", clue.Word, clue.Word)
		q.SpeakLang = "en-US"
		q.AudioURL = ""
		q.VisualEmoji = clue.Emoji
		q.Options = r.buildCharOptions(sk, requiredEnglish26, variant+2)
		q.AnswerID = "opt_" + sk.TargetChar
		return NormalizeQuestion(q), true
	default:
		return Question{}, false
	}
}

func (r *Repository) findSkillBaseQuestions(skillID string) (Question, Question) {
	var listenQ, writeQ Question
	for _, q := range r.questionsBySkill[skillID] {
		if q.Format == "handwriting" && writeQ.ID == "" {
			writeQ = q
		}
		if q.Format != "handwriting" && listenQ.ID == "" {
			listenQ = q
		}
	}
	return listenQ, writeQ
}

func (r *Repository) buildCharOptions(sk Skill, charset []string, variant int) []QuestionOption {
	seen := map[string]bool{sk.TargetChar: true}
	opts := []QuestionOption{{ID: "opt_" + sk.TargetChar, Label: sk.TargetChar}}
	dIdx := 0

	for _, peerID := range sk.ConfusionPeers {
		if len(opts) >= 4 {
			break
		}
		if peer, ok := r.skillByID[peerID]; ok && peer.TargetChar != "" && !seen[peer.TargetChar] {
			seen[peer.TargetChar] = true
			opts = append(opts, QuestionOption{ID: fmt.Sprintf("opt_d%d_%s", dIdx, peer.TargetChar), Label: peer.TargetChar})
			dIdx++
		}
	}

	targetIdx := 0
	for i, ch := range charset {
		if ch == sk.TargetChar {
			targetIdx = i
			break
		}
	}
	step := 3 + (variant % 5)
	start := (targetIdx + 1 + variant*5) % len(charset)
	for i := 0; i < len(charset) && len(opts) < 4; i++ {
		ch := charset[(start+i*step)%len(charset)]
		if seen[ch] {
			continue
		}
		seen[ch] = true
		opts = append(opts, QuestionOption{ID: fmt.Sprintf("opt_d%d_%s", dIdx, ch), Label: ch})
		dIdx++
	}
	return opts
}
