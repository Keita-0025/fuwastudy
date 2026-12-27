package curriculum

import (
	"fmt"
	"strconv"
	"strings"
)

type mathMotif struct {
	Name  string
	Emoji string
}

var mathMotifs = []mathMotif{
	{Name: "いちご", Emoji: "🍓"},
	{Name: "りんご", Emoji: "🍎"},
	{Name: "みかん", Emoji: "🍊"},
	{Name: "ほし", Emoji: "⭐"},
	{Name: "ふうせん", Emoji: "🎈"},
	{Name: "あめ", Emoji: "🍬"},
}

var ordinalLineups = [][]string{
	{"🐶", "🐱", "🐰", "🐻"},
	{"🐼", "🐨", "🦊", "🐸"},
	{"🐥", "🐧", "🦉", "🦆"},
	{"🦁", "🐯", "🐵", "🐘"},
}

func (r *Repository) DynamicCandidates(skillID string) []Question {
	sk, ok := r.skillByID[skillID]
	if !ok {
		return nil
	}
	switch sk.SubjectID {
	case "math":
		return r.mathDynamicCandidates(sk)
	case "clock":
		return r.clockDynamicCandidates(sk)
	case "japanese":
		return r.japaneseDynamicCandidates(sk)
	case "english":
		return r.englishDynamicCandidates(sk)
	default:
		return r.QuestionsBySkill(skillID)
	}
}

func (r *Repository) DecodeDynamicQuestion(id string) (Question, bool) {
	if !strings.HasPrefix(id, "dyn:") {
		return Question{}, false
	}
	parts := strings.Split(id, ":")
	if len(parts) < 4 {
		return Question{}, false
	}
	subjectID := parts[1]
	skillID := parts[2]
	sk, ok := r.skillByID[skillID]
	if !ok || sk.SubjectID != subjectID {
		return Question{}, false
	}
	var q Question
	var decoded bool
	switch subjectID {
	case "math":
		q, decoded = decodeMathDynamic(sk, parts[3:])
	case "clock":
		q, decoded = decodeClockDynamic(sk, parts[3:])
	case "japanese":
		q, decoded = r.decodeJapaneseDynamic(sk, parts[3:])
	case "english":
		q, decoded = r.decodeEnglishDynamic(sk, parts[3:])
	default:
		return Question{}, false
	}
	if !decoded || q.ID != id {
		return Question{}, false
	}
	return q, true
}

func (r *Repository) mathDynamicCandidates(sk Skill) []Question {
	specs := mathParamSpecs(sk.ID)
	out := make([]Question, 0, len(specs))
	for _, sp := range specs {
		if q, ok := buildMathDynamic(sk, sp[0], sp[1], sp[2]); ok {
			out = append(out, q)
		}
	}
	if len(out) == 0 {
		return r.QuestionsBySkill(sk.ID)
	}
	return out
}

func mathParamSpecs(skillID string) [][3]int {
	switch skillID {
	case "math_num_zero":
		return [][3]int{{3, 3, 0}, {4, 4, 1}, {5, 5, 2}, {6, 6, 4}, {7, 7, 5}}
	case "math_num_compare":
		return [][3]int{{6, 3, 0}, {4, 8, 1}, {9, 5, 2}, {2, 7, 3}, {8, 6, 4}, {3, 5, 5}}
	case "math_ordinal":
		return [][3]int{{1, 0, 0}, {2, 0, 1}, {3, 0, 2}, {4, 0, 3}, {2, 1, 0}, {3, 1, 2}}
	case "math_comp_5":
		return [][3]int{{1, 4, 0}, {2, 3, 1}, {3, 2, 2}, {4, 1, 4}}
	case "math_comp_10":
		return [][3]int{{6, 4, 0}, {7, 3, 1}, {8, 2, 2}, {4, 6, 3}, {9, 1, 4}, {5, 5, 5}}
	case "math_add_1_2":
		return [][3]int{{1, 2, 0}, {2, 1, 1}, {1, 3, 2}, {3, 1, 3}, {1, 1, 4}}
	case "math_add_2_3":
		return [][3]int{{2, 3, 0}, {3, 2, 1}, {2, 2, 2}, {1, 4, 3}, {4, 1, 5}}
	case "math_add_4_3":
		return [][3]int{{4, 3, 0}, {3, 4, 1}, {4, 2, 2}, {5, 2, 3}, {3, 3, 4}, {5, 3, 5}}
	case "math_add_6_3":
		return [][3]int{{6, 3, 0}, {5, 4, 1}, {6, 2, 2}, {7, 2, 3}, {4, 5, 4}, {6, 4, 5}}
	case "math_add_7_5":
		return [][3]int{{7, 5, 0}, {8, 4, 1}, {9, 3, 2}, {6, 5, 3}, {8, 5, 4}, {7, 4, 5}}
	case "math_sub_rem_5_2":
		return [][3]int{{5, 2, 0}, {4, 1, 1}, {5, 3, 2}, {4, 2, 3}, {6, 2, 4}}
	case "math_sub_rem_8_3":
		return [][3]int{{8, 3, 0}, {7, 2, 1}, {9, 4, 2}, {8, 5, 3}, {10, 3, 4}, {7, 4, 5}}
	case "math_sub_diff_7_4":
		return [][3]int{{7, 4, 0}, {6, 3, 1}, {8, 5, 2}, {6, 2, 3}, {7, 3, 4}}
	case "math_sub_diff_9_5":
		return [][3]int{{9, 5, 0}, {8, 3, 1}, {10, 6, 2}, {9, 4, 3}, {10, 4, 4}}
	default:
		return nil
	}
}

func decodeMathDynamic(sk Skill, params []string) (Question, bool) {
	if len(params) != 3 {
		return Question{}, false
	}
	a, errA := strconv.Atoi(params[0])
	b, errB := strconv.Atoi(params[1])
	motifIdx, errM := strconv.Atoi(params[2])
	if errA != nil || errB != nil || errM != nil {
		return Question{}, false
	}
	return buildMathDynamic(sk, a, b, motifIdx)
}

func buildMathDynamic(sk Skill, a, b, motifIdx int) (Question, bool) {
	if sk.ID == "math_ordinal" {
		return buildMathOrdinalDynamic(sk, a, b, motifIdx)
	}
	if motifIdx < 0 || motifIdx >= len(mathMotifs) {
		return Question{}, false
	}
	motif := mathMotifs[motifIdx]
	switch sk.ID {
	case "math_num_zero":
		return buildMathZeroDynamic(sk, a, b, motifIdx, motif)
	case "math_num_compare":
		return buildMathCompareDynamic(sk, a, b, motifIdx, motif)
	case "math_comp_5":
		return buildMathCompDynamic(sk, a, b, 5, motifIdx, motif)
	case "math_comp_10":
		return buildMathCompDynamic(sk, a, b, 10, motifIdx, motif)
	case "math_add_1_2", "math_add_2_3":
		return buildMathAddDynamic(sk, a, b, 2, 5, "sum_le_5", 5, motifIdx, motif)
	case "math_add_4_3", "math_add_6_3":
		return buildMathAddDynamic(sk, a, b, 6, 10, "sum_ge_6", 10, motifIdx, motif)
	case "math_add_7_5":
		return buildMathAddDynamic(sk, a, b, 11, 15, "sum_ge_6", 10, motifIdx, motif)
	case "math_sub_rem_5_2":
		return buildMathSubDynamic(sk, a, b, 3, 6, "sub_remain", motifIdx, motif)
	case "math_sub_rem_8_3":
		return buildMathSubDynamic(sk, a, b, 6, 10, "sub_remain", motifIdx, motif)
	case "math_sub_diff_7_4", "math_sub_diff_9_5":
		return buildMathSubDynamic(sk, a, b, 5, 10, "sub_diff", motifIdx, motif)
	default:
		return Question{}, false
	}
}

func buildMathZeroDynamic(sk Skill, a, b, motifIdx int, motif mathMotif) (Question, bool) {
	if a < 2 || a > 9 || b != a {
		return Question{}, false
	}
	return NormalizeQuestion(Question{
		ID:            fmt.Sprintf("dyn:math:%s:%d:%d:%d", sk.ID, a, b, motifIdx),
		SkillID:       sk.ID,
		SubjectID:     "math",
		Layer:         1,
		Format:        "choice",
		Prompt:        fmt.Sprintf("%sが %dこ ありました。ぜんぶ なくなると のこりは いくつ？", motif.Name, a),
		SpeakText:     fmt.Sprintf("%sが %dこ ありました。ぜんぶ なくなると のこりは いくつ かな？", motif.Name, a),
		SpeakLang:     "ja-JP",
		VisualEmoji:   fmt.Sprintf("%s×%d → 🍽️", motif.Emoji, a),
		Options:       buildNumericOptions(0, []int{1, 2, a}),
		AnswerID:      "opt_0",
		DifficultyTag: "number_sense",
		Discovery: &DiscoveryConfig{
			Type:   "math_ten_box",
			Prompt: fmt.Sprintf("%sを ぜんぶ よけて、のこりが 0こ なのを たしかめよう！", motif.Name),
			Data:   map[string]any{"left_count": a, "right_count": a, "box_capacity": 10, "answer_text": "0"},
		},
	}), true
}

func buildMathCompareDynamic(sk Skill, a, b, motifIdx int, motif mathMotif) (Question, bool) {
	if a < 1 || a > 10 || b < 1 || b > 10 || a == b {
		return Question{}, false
	}
	ans := max(a, b)
	other := min(a, b)
	return NormalizeQuestion(Question{
		ID:            fmt.Sprintf("dyn:math:%s:%d:%d:%d", sk.ID, a, b, motifIdx),
		SkillID:       sk.ID,
		SubjectID:     "math",
		Layer:         1,
		Format:        "choice",
		Prompt:        fmt.Sprintf("%d と %d、かずが おおきいのは どっち？", a, b),
		SpeakText:     fmt.Sprintf("%d と %d、かずが おおきいのは どっち かな？", a, b),
		SpeakLang:     "ja-JP",
		VisualEmoji:   fmt.Sprintf("%s%d 🆚 %s%d", motif.Emoji, a, motif.Emoji, b),
		Options:       buildNumericOptions(ans, []int{other, ans + 1, max(0, other-1)}),
		AnswerID:      fmt.Sprintf("opt_%d", ans),
		DifficultyTag: "number_sense",
		Discovery: &DiscoveryConfig{
			Type:   "math_ten_box",
			Prompt: fmt.Sprintf("%d と %d の かずを くらべて、おおきい ほうを たしかめよう！", a, b),
			Data:   map[string]any{"left_count": ans, "right_count": other, "box_capacity": 10, "answer_text": strconv.Itoa(ans)},
		},
	}), true
}

func buildMathOrdinalDynamic(sk Skill, pos, dir, lineupIdx int) (Question, bool) {
	if lineupIdx < 0 || lineupIdx >= len(ordinalLineups) || pos < 1 || pos > 4 || (dir != 0 && dir != 1) {
		return Question{}, false
	}
	lineup := ordinalLineups[lineupIdx]
	targetIdx := pos - 1
	dirLabel := "ひだり"
	if dir == 1 {
		targetIdx = len(lineup) - pos
		dirLabel = "みぎ"
	}
	ansEmoji := lineup[targetIdx]
	opts := make([]QuestionOption, 0, len(lineup))
	opts = append(opts, QuestionOption{ID: "opt_" + ansEmoji, Label: ansEmoji, Emoji: ansEmoji})
	dIdx := 0
	for i, em := range lineup {
		if i == targetIdx {
			continue
		}
		opts = append(opts, QuestionOption{ID: fmt.Sprintf("opt_d%d_%s", dIdx, em), Label: em, Emoji: em})
		dIdx++
	}
	joined := strings.Join(lineup, "")
	return NormalizeQuestion(Question{
		ID:            fmt.Sprintf("dyn:math:%s:%d:%d:%d", sk.ID, pos, dir, lineupIdx),
		SkillID:       sk.ID,
		SubjectID:     "math",
		Layer:         1,
		Format:        "choice",
		Prompt:        fmt.Sprintf("%s の %sから %dばんめ は だれ？", joined, dirLabel, pos),
		SpeakText:     fmt.Sprintf("%sから %dばんめ は だれ かな？", dirLabel, pos),
		SpeakLang:     "ja-JP",
		VisualEmoji:   joined,
		Options:       opts,
		AnswerID:      "opt_" + ansEmoji,
		DifficultyTag: "ordinal",
		Discovery: &DiscoveryConfig{
			Type:   "math_ten_box",
			Prompt: fmt.Sprintf("%sから 1・2・3… と ゆびで かぞえて %dばんめを みつけよう！", dirLabel, pos),
			Data:   map[string]any{"left_count": pos, "right_count": 4 - pos, "box_capacity": 5, "answer_text": ansEmoji},
		},
	}), true
}

func buildMathCompDynamic(sk Skill, a, b, capVal, motifIdx int, motif mathMotif) (Question, bool) {
	if a < 1 || a >= capVal || b != capVal-a {
		return Question{}, false
	}
	tag := "complement_5"
	prompt := fmt.Sprintf("%sが %dこ あるよ。あと いくつで 5こ に なる？", motif.Name, a)
	if capVal == 10 {
		tag = "complement_10"
		prompt = fmt.Sprintf("%sが %dこ あるよ。あと いくつで 10の はこが まんたん？", motif.Name, a)
	}
	return NormalizeQuestion(Question{
		ID:            fmt.Sprintf("dyn:math:%s:%d:%d:%d", sk.ID, a, b, motifIdx),
		SkillID:       sk.ID,
		SubjectID:     "math",
		Layer:         1,
		Format:        "choice",
		Prompt:        prompt,
		SpeakText:     prompt,
		SpeakLang:     "ja-JP",
		VisualEmoji:   fmt.Sprintf("%s×%d ＋ ❓ = %d", motif.Emoji, a, capVal),
		Options:       buildNumericOptions(b, []int{b + 1, max(0, b-1), b + 2}),
		AnswerID:      fmt.Sprintf("opt_%d", b),
		DifficultyTag: tag,
		Discovery: &DiscoveryConfig{
			Type:   "math_ten_box",
			Prompt: fmt.Sprintf("%sを うごかして %dの はこを まんたんにしよう！", motif.Name, capVal),
			Data:   map[string]any{"left_count": a, "right_count": b, "box_capacity": capVal, "answer_text": strconv.Itoa(b)},
		},
	}), true
}

func buildMathAddDynamic(sk Skill, a, b, minSum, maxSum int, tag string, boxCap, motifIdx int, motif mathMotif) (Question, bool) {
	sum := a + b
	if a < 1 || b < 1 || a > 9 || b > 9 || sum < minSum || sum > maxSum {
		return Question{}, false
	}
	return NormalizeQuestion(Question{
		ID:            fmt.Sprintf("dyn:math:%s:%d:%d:%d", sk.ID, a, b, motifIdx),
		SkillID:       sk.ID,
		SubjectID:     "math",
		Layer:         1,
		Format:        "choice",
		Prompt:        fmt.Sprintf("%d + %d = ？", a, b),
		SpeakText:     fmt.Sprintf("%d たす %d は いくつ かな？", a, b),
		SpeakLang:     "ja-JP",
		VisualEmoji:   fmt.Sprintf("%s×%d ＋ %s×%d", motif.Emoji, a, motif.Emoji, b),
		Options:       buildNumericOptions(sum, []int{sum + 1, max(0, sum-1), sum + 2}),
		AnswerID:      fmt.Sprintf("opt_%d", sum),
		DifficultyTag: tag,
		Discovery: &DiscoveryConfig{
			Type:   "math_ten_box",
			Prompt: fmt.Sprintf("%sを はこに いれて %d + %d を じぶんで みつけよう！", motif.Name, a, b),
			Data:   map[string]any{"left_count": a, "right_count": b, "box_capacity": boxCap, "answer_text": strconv.Itoa(sum)},
		},
	}), true
}

func buildMathSubDynamic(sk Skill, a, b, minA, maxA int, tag string, motifIdx int, motif mathMotif) (Question, bool) {
	if a < minA || a > maxA || b < 1 || b >= a {
		return Question{}, false
	}
	diff := a - b
	boxCap := 10
	if a <= 5 {
		boxCap = 5
	}
	prompt := fmt.Sprintf("%sが %dこ ありました。%dこ なくなると のこりは いくつ？", motif.Name, a, b)
	if tag == "sub_diff" {
		prompt = fmt.Sprintf("%sが %dこ、⭐が %dこ。ちがいは いくつ？", motif.Name, a, b)
		if motif.Emoji == "⭐" {
			prompt = fmt.Sprintf("%sが %dこ、💖が %dこ。ちがいは いくつ？", motif.Name, a, b)
		}
	}
	return NormalizeQuestion(Question{
		ID:            fmt.Sprintf("dyn:math:%s:%d:%d:%d", sk.ID, a, b, motifIdx),
		SkillID:       sk.ID,
		SubjectID:     "math",
		Layer:         1,
		Format:        "choice",
		Prompt:        prompt,
		SpeakText:     prompt,
		SpeakLang:     "ja-JP",
		VisualEmoji:   fmt.Sprintf("%s×%d − %d", motif.Emoji, a, b),
		Options:       buildNumericOptions(diff, []int{diff + 1, max(0, diff-1), diff + 2}),
		AnswerID:      fmt.Sprintf("opt_%d", diff),
		DifficultyTag: tag,
		Discovery: &DiscoveryConfig{
			Type:   "math_ten_box",
			Prompt: fmt.Sprintf("%sを %dこ よけて のこりを たしかめよう！", motif.Name, b),
			Data:   map[string]any{"left_count": a, "right_count": b, "box_capacity": boxCap, "answer_text": strconv.Itoa(diff)},
		},
	}), true
}

func buildNumericOptions(answer int, rawDistractors []int) []QuestionOption {
	seen := map[int]bool{answer: true}
	opts := []QuestionOption{{ID: fmt.Sprintf("opt_%d", answer), Label: strconv.Itoa(answer)}}
	dIdx := 0
	candidates := append([]int{}, rawDistractors...)
	for offset := 1; offset <= 6; offset++ {
		candidates = append(candidates, answer+offset)
		if answer-offset >= 0 {
			candidates = append(candidates, answer-offset)
		}
	}
	for _, val := range candidates {
		if len(opts) >= 4 {
			break
		}
		if val < 0 || seen[val] {
			continue
		}
		seen[val] = true
		opts = append(opts, QuestionOption{ID: fmt.Sprintf("opt_d%d_%d", dIdx, val), Label: strconv.Itoa(val)})
		dIdx++
	}
	return opts
}

func (r *Repository) clockDynamicCandidates(sk Skill) []Question {
	var specs [][3]int
	switch sk.ID {
	case "clock_short_3":
		specs = [][3]int{{1, 0, 0}, {2, 0, 1}, {3, 0, 2}, {4, 0, 0}, {5, 0, 1}}
	case "clock_short_6":
		specs = [][3]int{{6, 0, 0}, {7, 0, 1}, {8, 0, 2}, {9, 0, 0}, {10, 0, 1}, {11, 0, 2}}
	case "clock_half_3":
		specs = [][3]int{{1, 30, 0}, {2, 30, 1}, {3, 30, 2}, {4, 30, 0}, {5, 30, 1}}
	case "clock_half_7":
		specs = [][3]int{{6, 30, 0}, {7, 30, 1}, {8, 30, 2}, {9, 30, 0}}
	case "clock_half_10":
		specs = [][3]int{{10, 30, 0}, {11, 30, 1}, {12, 30, 2}, {9, 30, 1}}
	default:
		return r.QuestionsBySkill(sk.ID)
	}
	out := make([]Question, 0, len(specs))
	for _, sp := range specs {
		if q, ok := buildClockDynamic(sk, sp[0], sp[1], sp[2]); ok {
			out = append(out, q)
		}
	}
	return out
}

func decodeClockDynamic(sk Skill, params []string) (Question, bool) {
	if len(params) != 3 {
		return Question{}, false
	}
	hour, errH := strconv.Atoi(params[0])
	minute, errM := strconv.Atoi(params[1])
	variant, errV := strconv.Atoi(params[2])
	if errH != nil || errM != nil || errV != nil {
		return Question{}, false
	}
	return buildClockDynamic(sk, hour, minute, variant)
}

func buildClockDynamic(sk Skill, hour, minute, variant int) (Question, bool) {
	if hour < 1 || hour > 12 || (minute != 0 && minute != 30) || variant < 0 || variant > 2 {
		return Question{}, false
	}
	if strings.HasPrefix(sk.ID, "clock_short_") && minute != 0 {
		return Question{}, false
	}
	if strings.HasPrefix(sk.ID, "clock_half_") && minute != 30 {
		return Question{}, false
	}
	nextHour := (hour % 12) + 1
	prevHour := ((hour + 10) % 12) + 1

	ansLabel := fmt.Sprintf("%dじ", hour)
	tag := "oclock"
	prompt := "とけいを みてね！いま なんじ？"
	speak := "とけいを みてね。いま なんじ かな？"
	distractors := []string{
		fmt.Sprintf("%dじ", nextHour),
		fmt.Sprintf("%dじ", prevHour),
		fmt.Sprintf("%dじはん", hour),
		"12じ",
	}
	if minute == 30 {
		ansLabel = fmt.Sprintf("%dじはん", hour)
		tag = "half_past"
		prompt = "みじかい はりと ながい はりを みてね！いま なんじ？"
		speak = "みじかい はりと ながい はりを みてね。いま なんじ かな？"
		distractors = []string{
			fmt.Sprintf("%dじはん", nextHour),
			fmt.Sprintf("%dじはん", prevHour),
			fmt.Sprintf("%dじ", hour),
			"6じ",
		}
	}
	switch variant {
	case 1:
		distractors[0], distractors[2] = distractors[2], distractors[0]
	case 2:
		distractors[1], distractors[3] = distractors[3], distractors[1]
	}

	opts := []QuestionOption{{ID: "opt_" + ansLabel, Label: ansLabel, Emoji: "⏰"}}
	seen := map[string]bool{ansLabel: true}
	dIdx := 0
	for _, label := range distractors {
		if len(opts) >= 4 || seen[label] {
			continue
		}
		seen[label] = true
		opts = append(opts, QuestionOption{ID: fmt.Sprintf("opt_d%d_%s", dIdx, label), Label: label, Emoji: "🕐"})
		dIdx++
	}

	return NormalizeQuestion(Question{
		ID:               fmt.Sprintf("dyn:clock:%s:%d:%d:%d", sk.ID, hour, minute, variant),
		SkillID:          sk.ID,
		SubjectID:        "clock",
		Layer:            1,
		Format:           "clock_read",
		Prompt:           prompt,
		SpeakText:        speak,
		SpeakLang:        "ja-JP",
		VisualEmoji:      "⏰",
		ClockHour:        hour,
		ClockMinute:      minute,
		Options:          opts,
		AnswerID:         "opt_" + ansLabel,
		DifficultyTag:    tag,
		ConfusionPairKey: fmt.Sprintf("%s<->%s", ansLabel, distractors[0]),
		Discovery: &DiscoveryConfig{
			Type:   "clock_room",
			Prompt: fmt.Sprintf("みじかい はりを ゆびで うごかして、%dの せんに つくまで「%dじの へや」なのを たしかめよう！", nextHour, hour),
			Data:   map[string]any{"room_hour": hour, "next_hour": nextHour, "target_minute": minute},
		},
	}), true
}
