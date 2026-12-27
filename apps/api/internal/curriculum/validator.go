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
	var errs []string

	seenSubjects := map[string]bool{}
	for _, s := range repo.subjects {
		if s.ID == "" {
			errs = append(errs, "subject has empty id")
			continue
		}
		if seenSubjects[s.ID] {
			errs = append(errs, fmt.Sprintf("duplicate subject id: %s", s.ID))
		}
		seenSubjects[s.ID] = true
		if s.LayerDefault < 1 || s.LayerDefault > 3 {
			errs = append(errs, fmt.Sprintf("subject %s has invalid layer_default: %d", s.ID, s.LayerDefault))
		}
	}

	seenUnits := map[string]bool{}
	for _, u := range repo.units {
		if seenUnits[u.ID] {
			errs = append(errs, fmt.Sprintf("duplicate unit id: %s", u.ID))
		}
		seenUnits[u.ID] = true
		if !seenSubjects[u.SubjectID] {
			errs = append(errs, fmt.Sprintf("unit %s references unknown subject %s", u.ID, u.SubjectID))
		}
		if len(u.SkillIDs) == 0 {
			errs = append(errs, fmt.Sprintf("unit %s has no skills", u.ID))
		}
	}

	seenSkills := map[string]bool{}
	hiraganaChars := map[string]bool{}
	englishChars := map[string]bool{}
	for _, sk := range repo.skills {
		if seenSkills[sk.ID] {
			errs = append(errs, fmt.Sprintf("duplicate skill id: %s", sk.ID))
		}
		seenSkills[sk.ID] = true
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

	for _, sk := range repo.skills {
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
	for _, u := range repo.units {
		for _, sid := range u.SkillIDs {
			if !seenSkills[sid] {
				errs = append(errs, fmt.Sprintf("unit %s references unknown skill %s", u.ID, sid))
			}
		}
	}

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

	seenQuestions := map[string]bool{}
	skillsWithQuestions := map[string]int{}
	for _, q := range repo.questions {
		if seenQuestions[q.ID] {
			errs = append(errs, fmt.Sprintf("duplicate question id: %s", q.ID))
		}
		seenQuestions[q.ID] = true
		sk, ok := repo.skillByID[q.SkillID]
		if !ok {
			errs = append(errs, fmt.Sprintf("question %s references unknown skill %s", q.ID, q.SkillID))
			continue
		}
		if q.SubjectID != sk.SubjectID {
			errs = append(errs, fmt.Sprintf("question %s subject %s mismatches skill subject %s", q.ID, q.SubjectID, sk.SubjectID))
		}
		skillsWithQuestions[q.SkillID]++

		if strings.TrimSpace(q.Prompt) == "" {
			errs = append(errs, fmt.Sprintf("question %s has empty prompt", q.ID))
		}
		if len(q.Options) == 0 {
			errs = append(errs, fmt.Sprintf("question %s has no options", q.ID))
		}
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
		if q.Format == "sentence_picture" && !q.AudioOff {
			errs = append(errs, fmt.Sprintf("layer-2 sentence_picture question %s must have audio_off=true", q.ID))
		}
		if q.Format == "handwriting" && q.ExpectedStrokes <= 0 {
			errs = append(errs, fmt.Sprintf("handwriting question %s must define expected_strokes > 0", q.ID))
		}
	}

	for _, sk := range repo.skills {
		if skillsWithQuestions[sk.ID] == 0 {
			errs = append(errs, fmt.Sprintf("skill %s has no questions", sk.ID))
		}
	}

	if len(repo.letters) < 30 {
		errs = append(errs, fmt.Sprintf("secret letters count %d is below v1 minimum 30", len(repo.letters)))
	}
	seenLetters := map[string]bool{}
	for _, l := range repo.letters {
		if seenLetters[l.ID] {
			errs = append(errs, fmt.Sprintf("duplicate letter id: %s", l.ID))
		}
		seenLetters[l.ID] = true
		if len(l.RequiredChars) == 0 {
			errs = append(errs, fmt.Sprintf("letter %s has no required_chars", l.ID))
		}
		for _, ch := range l.RequiredChars {
			if !hiraganaChars[ch] {
				errs = append(errs, fmt.Sprintf("letter %s requires undefined hiragana %s", l.ID, ch))
			}
		}
	}

	seenGacha := map[string]bool{}
	hasRarity := map[int]bool{}
	for _, it := range repo.gachaItems {
		if seenGacha[it.ID] {
			errs = append(errs, fmt.Sprintf("duplicate gacha item id: %s", it.ID))
		}
		seenGacha[it.ID] = true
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
