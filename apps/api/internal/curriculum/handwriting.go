package curriculum

import "math"

type StrokePoint struct {
	X float64 `json:"x"`
	Y float64 `json:"y"`
}

type HandwritingResult struct {
	Passed         bool   `json:"passed"`
	Score          int    `json:"score"`
	StrokeCountOK  bool   `json:"stroke_count_ok"`
	DirectionOK    bool   `json:"direction_ok"`
	StartEndOK     bool   `json:"start_end_ok"`
	MirrorDetected bool   `json:"mirror_detected"`
	Feedback       string `json:"feedback"`
}

type strokeTemplate struct {
	Start      StrokePoint
	Mid        StrokePoint
	End        StrokePoint
	Asymmetric bool
}

func st(sx, sy, mx, my, ex, ey float64, asym bool) strokeTemplate {
	return strokeTemplate{
		Start:      StrokePoint{X: sx, Y: sy},
		Mid:        StrokePoint{X: mx, Y: my},
		End:        StrokePoint{X: ex, Y: ey},
		Asymmetric: asym,
	}
}

var charTemplates = map[string][]strokeTemplate{
	"あ": {st(0.20, 0.25, 0.50, 0.24, 0.80, 0.25, true), st(0.48, 0.12, 0.46, 0.50, 0.48, 0.85, false), st(0.68, 0.36, 0.32, 0.65, 0.72, 0.78, true)},
	"い": {st(0.25, 0.20, 0.26, 0.55, 0.36, 0.78, true), st(0.70, 0.28, 0.75, 0.48, 0.78, 0.68, true)},
	"う": {st(0.38, 0.16, 0.52, 0.20, 0.65, 0.24, true), st(0.28, 0.46, 0.68, 0.50, 0.44, 0.86, true)},
	"え": {st(0.36, 0.18, 0.50, 0.22, 0.64, 0.24, true), st(0.26, 0.42, 0.50, 0.60, 0.80, 0.78, true)},
	"お": {st(0.20, 0.28, 0.42, 0.27, 0.62, 0.26, true), st(0.40, 0.14, 0.38, 0.65, 0.75, 0.72, true), st(0.72, 0.22, 0.78, 0.28, 0.84, 0.34, true)},
	"か": {st(0.22, 0.36, 0.52, 0.36, 0.52, 0.80, true), st(0.42, 0.16, 0.36, 0.50, 0.24, 0.82, true), st(0.72, 0.28, 0.78, 0.42, 0.84, 0.56, true)},
	"き": {st(0.24, 0.26, 0.50, 0.24, 0.76, 0.22, true), st(0.22, 0.46, 0.50, 0.44, 0.78, 0.42, true), st(0.44, 0.14, 0.52, 0.38, 0.62, 0.60, true), st(0.30, 0.72, 0.48, 0.82, 0.72, 0.80, true)},
	"く": {st(0.66, 0.16, 0.30, 0.50, 0.68, 0.86, true)},
	"け": {st(0.24, 0.18, 0.22, 0.50, 0.28, 0.82, true), st(0.48, 0.36, 0.66, 0.35, 0.84, 0.34, true), st(0.68, 0.18, 0.68, 0.55, 0.58, 0.84, true)},
	"こ": {st(0.28, 0.24, 0.52, 0.24, 0.74, 0.28, true), st(0.26, 0.74, 0.52, 0.82, 0.78, 0.76, true)},
	"さ": {st(0.22, 0.32, 0.50, 0.28, 0.78, 0.24, true), st(0.44, 0.14, 0.54, 0.38, 0.66, 0.58, true), st(0.28, 0.72, 0.48, 0.82, 0.72, 0.80, true)},
	"し": {st(0.32, 0.15, 0.34, 0.68, 0.78, 0.72, true)},
	"す": {st(0.20, 0.28, 0.50, 0.27, 0.80, 0.26, true), st(0.56, 0.14, 0.44, 0.56, 0.48, 0.86, true)},
	"せ": {st(0.18, 0.42, 0.50, 0.40, 0.82, 0.38, true), st(0.66, 0.18, 0.66, 0.45, 0.60, 0.62, true), st(0.36, 0.20, 0.36, 0.72, 0.74, 0.76, true)},
	"そ": {st(0.30, 0.22, 0.64, 0.34, 0.66, 0.82, true)},
	"た": {st(0.20, 0.28, 0.36, 0.26, 0.52, 0.24, true), st(0.36, 0.14, 0.32, 0.50, 0.24, 0.84, true), st(0.54, 0.46, 0.68, 0.45, 0.82, 0.46, true), st(0.52, 0.74, 0.68, 0.80, 0.82, 0.78, true)},
	"ち": {st(0.22, 0.28, 0.50, 0.26, 0.78, 0.24, true), st(0.44, 0.14, 0.64, 0.58, 0.42, 0.84, true)},
	"つ": {st(0.20, 0.40, 0.74, 0.44, 0.48, 0.78, true)},
	"て": {st(0.20, 0.26, 0.68, 0.34, 0.66, 0.82, true)},
	"と": {st(0.36, 0.16, 0.42, 0.34, 0.48, 0.50, true), st(0.74, 0.38, 0.32, 0.64, 0.76, 0.78, true)},
	"な": {st(0.20, 0.28, 0.36, 0.26, 0.52, 0.24, true), st(0.36, 0.14, 0.30, 0.46, 0.22, 0.72, true), st(0.68, 0.28, 0.74, 0.34, 0.80, 0.40, true), st(0.60, 0.48, 0.46, 0.76, 0.76, 0.74, true)},
	"に": {st(0.24, 0.18, 0.22, 0.50, 0.28, 0.82, true), st(0.50, 0.32, 0.66, 0.32, 0.80, 0.32, true), st(0.48, 0.72, 0.66, 0.78, 0.82, 0.76, true)},
	"ぬ": {st(0.28, 0.20, 0.40, 0.52, 0.62, 0.75, true), st(0.62, 0.24, 0.32, 0.62, 0.80, 0.72, true)},
	"ね": {st(0.32, 0.14, 0.32, 0.50, 0.32, 0.86, true), st(0.20, 0.34, 0.72, 0.48, 0.78, 0.76, true)},
	"の": {st(0.52, 0.22, 0.26, 0.64, 0.66, 0.82, true)},
	"は": {st(0.24, 0.18, 0.22, 0.50, 0.28, 0.82, true), st(0.46, 0.34, 0.64, 0.33, 0.82, 0.32, true), st(0.66, 0.18, 0.64, 0.72, 0.82, 0.76, true)},
	"ひ": {st(0.22, 0.26, 0.42, 0.78, 0.80, 0.56, true)},
	"ふ": {st(0.44, 0.16, 0.50, 0.22, 0.56, 0.26, true), st(0.46, 0.40, 0.56, 0.62, 0.48, 0.80, true), st(0.22, 0.62, 0.24, 0.70, 0.28, 0.78, true), st(0.76, 0.58, 0.80, 0.66, 0.84, 0.74, true)},
	"へ": {st(0.16, 0.56, 0.38, 0.34, 0.84, 0.66, true)},
	"ほ": {st(0.22, 0.18, 0.20, 0.50, 0.26, 0.82, true), st(0.46, 0.26, 0.64, 0.26, 0.82, 0.26, true), st(0.46, 0.46, 0.64, 0.46, 0.82, 0.46, true), st(0.66, 0.28, 0.64, 0.74, 0.82, 0.76, true)},
	"ま": {st(0.22, 0.28, 0.50, 0.28, 0.78, 0.28, true), st(0.24, 0.48, 0.50, 0.48, 0.76, 0.48, true), st(0.52, 0.14, 0.44, 0.74, 0.76, 0.76, true)},
	"み": {st(0.26, 0.24, 0.44, 0.68, 0.82, 0.66, true), st(0.76, 0.42, 0.72, 0.64, 0.64, 0.84, true)},
	"む": {st(0.20, 0.30, 0.40, 0.29, 0.60, 0.28, true), st(0.42, 0.14, 0.42, 0.72, 0.80, 0.72, true), st(0.72, 0.26, 0.78, 0.32, 0.84, 0.38, true)},
	"め": {st(0.28, 0.20, 0.40, 0.52, 0.58, 0.75, true), st(0.64, 0.24, 0.34, 0.62, 0.62, 0.80, true)},
	"も": {st(0.48, 0.14, 0.42, 0.68, 0.74, 0.76, true), st(0.24, 0.34, 0.48, 0.34, 0.70, 0.34, true), st(0.24, 0.54, 0.48, 0.54, 0.70, 0.54, true)},
	"や": {st(0.18, 0.46, 0.68, 0.34, 0.68, 0.66, true), st(0.50, 0.16, 0.54, 0.24, 0.58, 0.32, true), st(0.32, 0.22, 0.40, 0.52, 0.50, 0.84, true)},
	"ゆ": {st(0.24, 0.22, 0.72, 0.46, 0.50, 0.74, true), st(0.58, 0.16, 0.58, 0.52, 0.54, 0.86, true)},
	"よ": {st(0.50, 0.32, 0.66, 0.32, 0.80, 0.32, true), st(0.48, 0.16, 0.42, 0.74, 0.76, 0.76, true)},
	"ら": {st(0.38, 0.16, 0.52, 0.22, 0.64, 0.26, true), st(0.34, 0.36, 0.66, 0.56, 0.44, 0.86, true)},
	"り": {st(0.28, 0.20, 0.28, 0.50, 0.34, 0.72, true), st(0.70, 0.18, 0.72, 0.54, 0.54, 0.86, true)},
	"る": {st(0.28, 0.22, 0.64, 0.52, 0.56, 0.82, true)},
	"れ": {st(0.32, 0.14, 0.32, 0.50, 0.32, 0.86, true), st(0.20, 0.34, 0.66, 0.44, 0.82, 0.76, true)},
	"ろ": {st(0.28, 0.22, 0.66, 0.54, 0.42, 0.84, true)},
	"わ": {st(0.32, 0.14, 0.32, 0.50, 0.32, 0.86, true), st(0.20, 0.34, 0.74, 0.48, 0.52, 0.82, true)},
	"を": {st(0.22, 0.26, 0.50, 0.25, 0.76, 0.24, true), st(0.44, 0.14, 0.48, 0.46, 0.66, 0.62, true), st(0.76, 0.44, 0.36, 0.68, 0.76, 0.82, true)},
	"ん": {st(0.50, 0.15, 0.32, 0.72, 0.82, 0.72, true)},
}

var charTemplateVariants = map[string][][]strokeTemplate{
	"き": {
		{
			st(0.24, 0.26, 0.50, 0.24, 0.76, 0.22, true),
			st(0.22, 0.46, 0.50, 0.44, 0.78, 0.42, true),
			st(0.44, 0.14, 0.58, 0.62, 0.72, 0.80, true),
		},
	},
	"さ": {
		{
			st(0.22, 0.32, 0.50, 0.28, 0.78, 0.24, true),
			st(0.44, 0.14, 0.60, 0.62, 0.72, 0.80, true),
		},
	},
	"り": {
		{
			st(0.28, 0.20, 0.68, 0.42, 0.54, 0.86, true),
		},
	},
	"そ": {
		{
			st(0.30, 0.20, 0.64, 0.24, 0.34, 0.46, true),
			st(0.22, 0.48, 0.68, 0.52, 0.62, 0.84, true),
		},
	},
	"ふ": {
		{
			st(0.44, 0.16, 0.58, 0.52, 0.46, 0.80, true),
			st(0.22, 0.62, 0.24, 0.70, 0.28, 0.78, true),
			st(0.76, 0.58, 0.80, 0.66, 0.84, 0.74, true),
		},
	},
}

func templatesForChar(targetChar string) ([][]strokeTemplate, bool) {
	base, ok := charTemplates[targetChar]
	if !ok {
		return nil, false
	}
	extra := charTemplateVariants[targetChar]
	out := make([][]strokeTemplate, 0, 1+len(extra))
	out = append(out, base)
	out = append(out, extra...)
	return out, true
}

func EvaluateHandwriting(targetChar string, expectedStrokes int, strokes [][]StrokePoint) HandwritingResult {
	if len(strokes) == 0 {
		return HandwritingResult{
			Passed:   false,
			Score:    0,
			Feedback: "ゆびで おおきく かいてから「できた！」を おしてね",
		}
	}

	validStrokes, totalLength := filterValidStrokes(strokes)
	if len(validStrokes) == 0 || totalLength < 0.18 {
		return HandwritingResult{
			Passed:   false,
			Score:    15,
			Feedback: "もう少し おおきく のびのび かいてみよう！",
		}
	}

	if expectedStrokes <= 0 {
		expectedStrokes = len(validStrokes)
	}

	variants, hasTemplate := templatesForChar(targetChar)
	if !hasTemplate {
		strokeDiff := int(math.Abs(float64(len(validStrokes) - expectedStrokes)))
		strokeCountOK := strokeDiff == 0 || (expectedStrokes >= 3 && strokeDiff <= 1)
		return evaluateGenericStrokes(expectedStrokes, validStrokes, strokeCountOK)
	}

	mirroredStrokes := mirrorStrokesHorizontally(validStrokes)
	hasMultipleVariants := len(variants) > 1
	best := evaluateAgainstVariant(validStrokes, mirroredStrokes, variants[0], expectedStrokes, hasMultipleVariants)
	for _, tplSet := range variants[1:] {
		cand := evaluateAgainstVariant(validStrokes, mirroredStrokes, tplSet, len(tplSet), hasMultipleVariants)
		if isBetterHandwritingResult(cand, best) {
			best = cand
		}
	}
	return best
}

func evaluateAgainstVariant(validStrokes, mirroredStrokes [][]StrokePoint, templates []strokeTemplate, expectedStrokes int, strictStrokeCount bool) HandwritingResult {
	targetCount := len(templates)
	if !strictStrokeCount && expectedStrokes > 0 {
		targetCount = expectedStrokes
	}
	strokeDiff := int(math.Abs(float64(len(validStrokes) - targetCount)))
	strokeCountOK := strokeDiff == 0 || (!strictStrokeCount && targetCount >= 3 && strokeDiff <= 1)

	normalScore, dirOK, startEndOK := scoreAgainstTemplates(validStrokes, templates)
	mirroredScore, _, _ := scoreAgainstTemplates(mirroredStrokes, templates)
	mirrorDetected := hasAsymmetricTemplate(templates) && mirroredScore > normalScore+0.12 && normalScore < 0.72

	finalScore := computeTemplateScore(normalScore, strokeCountOK, mirrorDetected)
	passed := strokeCountOK && dirOK && startEndOK && !mirrorDetected && finalScore >= 60

	return HandwritingResult{
		Passed:         passed,
		Score:          clampScore(finalScore),
		StrokeCountOK:  strokeCountOK,
		DirectionOK:    dirOK,
		StartEndOK:     startEndOK,
		MirrorDetected: mirrorDetected,
		Feedback:       handwritingFeedback(mirrorDetected, strokeCountOK, dirOK, startEndOK, passed),
	}
}

func isBetterHandwritingResult(cand, cur HandwritingResult) bool {
	if cand.Passed != cur.Passed {
		return cand.Passed
	}
	if cand.StrokeCountOK != cur.StrokeCountOK {
		return cand.StrokeCountOK
	}
	if cand.MirrorDetected != cur.MirrorDetected {
		return cand.MirrorDetected
	}
	return cand.Score > cur.Score
}

func filterValidStrokes(strokes [][]StrokePoint) ([][]StrokePoint, float64) {
	valid := make([][]StrokePoint, 0, len(strokes))
	totalLength := 0.0
	for _, s := range strokes {
		if len(s) < 2 {
			continue
		}
		segLen := strokeLength(s)
		if segLen < 0.08 {
			continue
		}
		totalLength += segLen
		valid = append(valid, s)
	}
	return valid, totalLength
}

func hasAsymmetricTemplate(templates []strokeTemplate) bool {
	for _, t := range templates {
		if t.Asymmetric {
			return true
		}
	}
	return false
}

func computeTemplateScore(normalScore float64, strokeCountOK, mirrorDetected bool) int {
	finalScore := int(math.Round(normalScore * 100))
	if !strokeCountOK {
		finalScore = int(math.Round(float64(finalScore) * 0.6))
	}
	if mirrorDetected {
		finalScore = min(finalScore, 45)
	}
	return finalScore
}

func handwritingFeedback(mirrorDetected, strokeCountOK, dirOK, startEndOK, passed bool) string {
	switch {
	case mirrorDetected:
		return "おしい！むきが はんたいに なっているかも。もういちど みてみよう！"
	case !strokeCountOK:
		return "おしい！せんの かずを かぞえて もういちど チャレンジしよう！"
	case !dirOK:
		return "おしい！かく むき（うごかし方）を たしかめて もういちど かいてみよう！"
	case !startEndOK || !passed:
		return "もう すこし！はじめる ばしょを みて ゆったり かいてみよう！"
	default:
		return "とっても じょうずに かけたね！きらきら はなまる！"
	}
}

func evaluateGenericStrokes(expected int, strokes [][]StrokePoint, strokeCountOK bool) HandwritingResult {
	spanX, spanY := strokesBoundingSpan(strokes)
	spanOK := spanX >= 0.15 || spanY >= 0.15
	score := 85
	if !strokeCountOK {
		score -= 35
	}
	if !spanOK {
		score -= 30
	}
	passed := strokeCountOK && spanOK && len(strokes) > 0 && expected > 0
	feedback := "じょうずに かけたね！きらきら はなまる！"
	if !strokeCountOK {
		feedback = "おしい！せんの かずを かぞえて もういちど かいてみよう！"
	} else if !spanOK {
		feedback = "ますの なかに おおきく かいてみよう！"
	}
	return HandwritingResult{
		Passed:        passed,
		Score:         clampScore(score),
		StrokeCountOK: strokeCountOK,
		DirectionOK:   spanOK,
		StartEndOK:    spanOK,
		Feedback:      feedback,
	}
}

func strokesBoundingSpan(strokes [][]StrokePoint) (float64, float64) {
	minX, maxX, minY, maxY := 1.0, 0.0, 1.0, 0.0
	for _, s := range strokes {
		for _, pt := range s {
			minX = min(minX, pt.X)
			maxX = max(maxX, pt.X)
			minY = min(minY, pt.Y)
			maxY = max(maxY, pt.Y)
		}
	}
	return maxX - minX, maxY - minY
}

func scoreAgainstTemplates(strokes [][]StrokePoint, templates []strokeTemplate) (float64, bool, bool) {
	pairs := min(len(strokes), len(templates))
	if pairs == 0 {
		return 0, false, false
	}
	totalScore := 0.0
	dirPassCount := 0
	posPassCount := 0
	for i := 0; i < pairs; i++ {
		st := strokes[i]
		tpl := templates[i]
		start := st[0]
		mid := strokeMidpoint(st)
		end := st[len(st)-1]

		startDist := dist(start, tpl.Start)
		midDist := dist(mid, tpl.Mid)
		endDist := dist(end, tpl.End)
		posScore := math.Max(0, 1.0-(startDist*0.35+midDist*0.35+endDist*0.30)/0.55)
		if startDist <= 0.42 && midDist <= 0.45 && endDist <= 0.48 {
			posPassCount++
		}

		dir1 := directionCosine(start, mid, tpl.Start, tpl.Mid)
		dir2 := directionCosine(mid, end, tpl.Mid, tpl.End)
		dirOverall := directionCosine(start, end, tpl.Start, tpl.End)
		dirSim := dir1*0.35 + dir2*0.35 + dirOverall*0.30
		dirScore := (dirSim + 1.0) / 2.0
		if dirSim >= 0.20 {
			dirPassCount++
		}

		totalScore += posScore*0.58 + dirScore*0.42
	}
	avg := totalScore / float64(len(templates))
	requiredPass := int(math.Ceil(float64(pairs) * 0.65))
	dirOK := dirPassCount >= requiredPass
	startEndOK := posPassCount >= requiredPass
	return avg, dirOK, startEndOK
}

func strokeMidpoint(st []StrokePoint) StrokePoint {
	total := strokeLength(st)
	if total <= 1e-6 {
		return st[len(st)/2]
	}
	half := total / 2.0
	acc := 0.0
	for i := 1; i < len(st); i++ {
		seg := dist(st[i-1], st[i])
		if acc+seg >= half && seg > 0 {
			t := (half - acc) / seg
			return StrokePoint{
				X: st[i-1].X + (st[i].X-st[i-1].X)*t,
				Y: st[i-1].Y + (st[i].Y-st[i-1].Y)*t,
			}
		}
		acc += seg
	}
	return st[len(st)/2]
}

func mirrorStrokesHorizontally(strokes [][]StrokePoint) [][]StrokePoint {
	out := make([][]StrokePoint, len(strokes))
	for i, st := range strokes {
		mir := make([]StrokePoint, len(st))
		for j, pt := range st {
			mir[j] = StrokePoint{X: 1.0 - pt.X, Y: pt.Y}
		}
		out[i] = mir
	}
	return out
}

func strokeLength(st []StrokePoint) float64 {
	total := 0.0
	for i := 1; i < len(st); i++ {
		total += dist(st[i-1], st[i])
	}
	return total
}

func dist(a, b StrokePoint) float64 {
	return math.Hypot(a.X-b.X, a.Y-b.Y)
}

func directionCosine(aStart, aEnd, bStart, bEnd StrokePoint) float64 {
	ax, ay := aEnd.X-aStart.X, aEnd.Y-aStart.Y
	bx, by := bEnd.X-bStart.X, bEnd.Y-bStart.Y
	na := math.Hypot(ax, ay)
	nb := math.Hypot(bx, by)
	if na < 1e-6 || nb < 1e-6 {
		return 0
	}
	return (ax*bx + ay*by) / (na * nb)
}

func clampScore(v int) int {
	if v < 0 {
		return 0
	}
	if v > 100 {
		return 100
	}
	return v
}
