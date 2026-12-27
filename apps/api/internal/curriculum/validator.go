package curriculum

import (
	"fmt"
	"strings"
)

var requiredHiragana46 = []string{
	"あ", "い", "う", "え", "お",
	"か", "き", "く", "け", "こ",
	"さ", "し", "す", "せ", "そ",
	"た", "ち", "つ", "て", "と",
	"な", "に", "ぬ", "ね", "の",
	"は", "ひ", "ふ", "へ", "ほ",
	"ま", "み", "む", "め", "も",
	"や", "ゆ", "よ",
	"ら", "り", "る", "れ", "ろ",
	"わ", "を", "ん",
}

var requiredEnglish26 = []string{
	"A", "B", "C", "D", "E", "F", "G", "H", "I", "J", "K", "L", "M",
	"N", "O", "P", "Q", "R", "S", "T", "U", "V", "W", "X", "Y", "Z",
}

func Validate(repo *Repository) []string {
	seenSubjects, errs := validateSubjects(repo.subjects)

	seenUnits, unitErrs := validateUnits(repo.units, seenSubjects)
	errs = append(errs, unitErrs...)

	seenSkills, hiraganaChars, englishChars, skillErrs := validateSkills(repo.skills, seenSubjects, seenUnits)
	errs = append(errs, skillErrs...)
	errs = append(errs, validateSkillReferences(repo.skills, repo.units, seenSkills)...)
	errs = append(errs, validateRequiredCharSets(hiraganaChars, englishChars)...)

	skillsWithQuestions, qErrs := validateQuestions(repo)
	errs = append(errs, qErrs...)
	for _, sk := range repo.skills {
		if skillsWithQuestions[sk.ID] == 0 {
			errs = append(errs, fmt.Sprintf("skill %s has no questions", sk.ID))
		}
	}

	errs = append(errs, validateLetters(repo.letters, hiraganaChars)...)
	errs = append(errs, validateGachaItems(repo.gachaItems)...)
	return errs
}

func validateSubjects(subjects []SubjectPlugin) (map[string]bool, []string) {
	var errs []string
	seen := map[string]bool{}
	for _, s := range subjects {
		if s.ID == "" {
			errs = append(errs, "subject has empty id")
			continue
		}
		if seen[s.ID] {
			errs = append(errs, fmt.Sprintf("duplicate subject id: %s", s.ID))
		}
		seen[s.ID] = true
		if s.LayerDefault < 1 || s.LayerDefault > 3 {
			errs = append(errs, fmt.Sprintf("subject %s has invalid layer_default: %d", s.ID, s.LayerDefault))
		}
	}
	return seen, errs
}

func validateUnits(units []UnitBlock, seenSubjects map[string]bool) (map[string]bool, []string) {
	var errs []string
	seen := map[string]bool{}
	for _, u := range units {
		if seen[u.ID] {
			errs = append(errs, fmt.Sprintf("duplicate unit id: %s", u.ID))
		}
		seen[u.ID] = true
		if !seenSubjects[u.SubjectID] {
			errs = append(errs, fmt.Sprintf("unit %s references unknown subject %s", u.ID, u.SubjectID))
		}
		if len(u.SkillIDs) == 0 {
			errs = append(errs, fmt.Sprintf("unit %s has no skills", u.ID))
		}
	}
	return seen, errs
}

func validateSkills(skills []Skill, seenSubjects, seenUnits map[string]bool) (map[string]bool, map[string]bool, map[string]bool, []string) {
	var errs []string
	seen := map[string]bool{}
	hiraganaChars := map[string]bool{}
	englishChars := map[string]bool{}
	for _, sk := range skills {
		if seen[sk.ID] {
			errs = append(errs, fmt.Sprintf("duplicate skill id: %s", sk.ID))
		}
		seen[sk.ID] = true
		if !seenSubjects[sk.SubjectID] {
			errs = append(errs, fmt.Sprintf("skill %s references unknown subject %s", sk.ID, sk.SubjectID))
		}
		if !seenUnits[sk.UnitID] {
			errs = append(errs, fmt.Sprintf("skill %s references unknown unit %s", sk.ID, sk.UnitID))
		}
		if sk.Layer < 1 || sk.Layer > 3 {
			errs = append(errs, fmt.Sprintf("skill %s has invalid layer %d", sk.ID, sk.Layer))
		}
		if sk.SubjectID == "japanese" && sk.TargetChar != "" {
			hiraganaChars[sk.TargetChar] = true
		}
		if sk.SubjectID == "english" && sk.TargetChar != "" {
			englishChars[sk.TargetChar] = true
		}
	}
	return seen, hiraganaChars, englishChars, errs
}

func validateSkillReferences(skills []Skill, units []UnitBlock, seenSkills map[string]bool) []string {
	var errs []string
	for _, sk := range skills {
		for _, pre := range sk.PrerequisiteIDs {
			if !seenSkills[pre] {
				errs = append(errs, fmt.Sprintf("skill %s has unknown prerequisite %s", sk.ID, pre))
			}
		}
		for _, peer := range sk.ConfusionPeers {
			if !seenSkills[peer] {
				errs = append(errs, fmt.Sprintf("skill %s has unknown confusion peer %s", sk.ID, peer))
			}
		}
	}
	for _, u := range units {
		for _, sid := range u.SkillIDs {
			if !seenSkills[sid] {
				errs = append(errs, fmt.Sprintf("unit %s references unknown skill %s", u.ID, sid))
			}
		}
	}
	return errs
}

func validateRequiredCharSets(hiraganaChars, englishChars map[string]bool) []string {
	var errs []string
	for _, ch := range requiredHiragana46 {
		if !hiraganaChars[ch] {
			errs = append(errs, fmt.Sprintf("missing hiragana 46 skill: %s", ch))
		}
	}
	for _, ch := range requiredEnglish26 {
		if !englishChars[ch] {
			errs = append(errs, fmt.Sprintf("missing english A-Z skill: %s", ch))
		}
	}
	return errs
}

var seion46AllowedRunes = buildSeion46AllowedRunes()

func buildSeion46AllowedRunes() map[rune]bool {
	m := make(map[rune]bool, len(requiredHiragana46)+6)
	for _, s := range requiredHiragana46 {
		for _, r := range s {
			m[r] = true
		}
	}
	for _, r := range []rune{' ', '　', '、', '。', '「', '」'} {
		m[r] = true
	}
	return m
}

func ValidateLayer2SeionPrompt(prompt string) (bool, rune) {
	if strings.TrimSpace(prompt) == "" {
		return false, 0
	}
	for _, r := range prompt {
		if !seion46AllowedRunes[r] {
			return false, r
		}
	}
	return true, 0
}

func validateQuestions(repo *Repository) (map[string]int, []string) {
	var errs []string
	seen := map[string]bool{}
	skillsWithQuestions := map[string]int{}
	for _, q := range repo.questions {
		if seen[q.ID] {
			errs = append(errs, fmt.Sprintf("duplicate question id: %s", q.ID))
		}
		seen[q.ID] = true
		sk, ok := repo.skillByID[q.SkillID]
		if !ok {
			errs = append(errs, fmt.Sprintf("question %s references unknown skill %s", q.ID, q.SkillID))
			continue
		}
		if q.SubjectID != sk.SubjectID {
			errs = append(errs, fmt.Sprintf("question %s subject %s mismatches skill subject %s", q.ID, q.SubjectID, sk.SubjectID))
		}
		skillsWithQuestions[q.SkillID]++
		errs = append(errs, validateQuestionBody(q)...)
	}
	for _, sk := range repo.skills {
		if (sk.SubjectID == "reading" || sk.SubjectID == "thinking") && skillsWithQuestions[sk.ID] < 3 {
			errs = append(errs, fmt.Sprintf("skill %s (%s) must have at least 3 question variants, got %d", sk.ID, sk.SubjectID, skillsWithQuestions[sk.ID]))
		}
	}
	return skillsWithQuestions, errs
}

func validateQuestionBody(q Question) []string {
	var errs []string
	if strings.TrimSpace(q.Prompt) == "" {
		errs = append(errs, fmt.Sprintf("question %s has empty prompt", q.ID))
	}
	if len(q.Options) == 0 {
		errs = append(errs, fmt.Sprintf("question %s has no options", q.ID))
	}
	errs = append(errs, validateQuestionOptions(q)...)
	if q.Format == "sentence_picture" && (!q.AudioOff || q.AllowAudioRead) {
		errs = append(errs, fmt.Sprintf("layer-2 sentence_picture question %s must have audio_off=true and allow_audio_read=false", q.ID))
	}
	if q.AllowAudioRead == q.AudioOff {
		errs = append(errs, fmt.Sprintf("question %s has inconsistent audio_off=%v and allow_audio_read=%v", q.ID, q.AudioOff, q.AllowAudioRead))
	}
	if q.TargetResponseMs <= 0 {
		errs = append(errs, fmt.Sprintf("question %s must have target_response_ms > 0", q.ID))
	}
	if q.Layer == 2 && q.Format == "sentence_picture" {
		if ok, bad := ValidateLayer2SeionPrompt(q.Prompt); !ok {
			errs = append(errs, fmt.Sprintf("layer-2 sentence_picture question %s contains non-seion46 character %q in prompt %q", q.ID, bad, q.Prompt))
		}
	}
	if q.Format == "handwriting" && q.ExpectedStrokes <= 0 {
		errs = append(errs, fmt.Sprintf("handwriting question %s must define expected_strokes > 0", q.ID))
	}
	return errs
}

func validateQuestionOptions(q Question) []string {
	var errs []string
	optIDs := map[string]bool{}
	optLabels := map[string]bool{}
	answerMatches := 0
	for _, opt := range q.Options {
		if optIDs[opt.ID] {
			errs = append(errs, fmt.Sprintf("question %s has duplicate option id %s", q.ID, opt.ID))
		}
		optIDs[opt.ID] = true
		if optLabels[opt.Label] {
			errs = append(errs, fmt.Sprintf("question %s has duplicate option label %s", q.ID, opt.Label))
		}
		optLabels[opt.Label] = true
		if opt.ID == q.AnswerID {
			answerMatches++
		}
	}
	if answerMatches != 1 {
		errs = append(errs, fmt.Sprintf("question %s answer_id %s matched %d options (must be 1)", q.ID, q.AnswerID, answerMatches))
	}
	return errs
}

func validateLetters(letters []SecretLetter, hiraganaChars map[string]bool) []string {
	var errs []string
	if len(letters) < 30 {
		errs = append(errs, fmt.Sprintf("secret letters count %d is below v1 minimum 30", len(letters)))
	}
	seen := map[string]bool{}
	for _, l := range letters {
		if seen[l.ID] {
			errs = append(errs, fmt.Sprintf("duplicate letter id: %s", l.ID))
		}
		seen[l.ID] = true
		if len(l.RequiredChars) == 0 {
			errs = append(errs, fmt.Sprintf("letter %s has no required_chars", l.ID))
		}
		for _, ch := range l.RequiredChars {
			if !hiraganaChars[ch] {
				errs = append(errs, fmt.Sprintf("letter %s requires undefined hiragana %s", l.ID, ch))
			}
		}
	}
	return errs
}

func validateGachaItems(items []GachaItem) []string {
	var errs []string
	seen := map[string]bool{}
	hasRarity := map[int]bool{}
	for _, it := range items {
		if seen[it.ID] {
			errs = append(errs, fmt.Sprintf("duplicate gacha item id: %s", it.ID))
		}
		seen[it.ID] = true
		if it.Rarity < 1 || it.Rarity > 3 {
			errs = append(errs, fmt.Sprintf("gacha item %s has invalid rarity %d", it.ID, it.Rarity))
		}
		if it.ShardCost <= 0 {
			errs = append(errs, fmt.Sprintf("gacha item %s must have shard_cost > 0", it.ID))
		}
		hasRarity[it.Rarity] = true
	}
	for r := 1; r <= 3; r++ {
		if !hasRarity[r] {
			errs = append(errs, fmt.Sprintf("gacha catalog missing rarity %d items", r))
		}
	}
	return errs
}
