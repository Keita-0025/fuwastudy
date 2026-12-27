package curriculum

import (
	"encoding/json"
	"fmt"
	"os"
)

type Repository struct {
	subjects           []SubjectPlugin
	units              []UnitBlock
	skills             []Skill
	questions          []Question
	letters            []SecretLetter
	gachaItems         []GachaItem
	subjectByID        map[string]SubjectPlugin
	unitByID           map[string]UnitBlock
	skillByID          map[string]Skill
	questionByID       map[string]Question
	questionsBySkill   map[string][]Question
	questionsBySubject map[string][]Question
	skillsBySubject    map[string][]Skill
}

type skillsFile struct {
	Subjects []SubjectPlugin `json:"subjects"`
	Units    []UnitBlock     `json:"units"`
	Skills   []Skill         `json:"skills"`
}

type questionsFile struct {
	Questions []Question `json:"questions"`
}

type lettersFile struct {
	Letters []SecretLetter `json:"letters"`
}

type gachaFile struct {
	Items []GachaItem `json:"items"`
}

func LoadFromDir(contentDir string) (*Repository, error) {
	root, err := os.OpenRoot(contentDir)
	if err != nil {
		return nil, fmt.Errorf("open content dir: %w", err)
	}
	defer func() { _ = root.Close() }()

	var sf skillsFile
	if err := readJSON(root, "skills.json", &sf); err != nil {
		return nil, fmt.Errorf("load skills.json: %w", err)
	}
	var qf questionsFile
	if err := readJSON(root, "questions.json", &qf); err != nil {
		return nil, fmt.Errorf("load questions.json: %w", err)
	}
	var lf lettersFile
	if err := readJSON(root, "letters.json", &lf); err != nil {
		return nil, fmt.Errorf("load letters.json: %w", err)
	}
	var gf gachaFile
	if err := readJSON(root, "gacha.json", &gf); err != nil {
		return nil, fmt.Errorf("load gacha.json: %w", err)
	}

	repo := &Repository{
		subjects:           sf.Subjects,
		units:              sf.Units,
		skills:             sf.Skills,
		questions:          qf.Questions,
		letters:            lf.Letters,
		gachaItems:         gf.Items,
		subjectByID:        make(map[string]SubjectPlugin, len(sf.Subjects)),
		unitByID:           make(map[string]UnitBlock, len(sf.Units)),
		skillByID:          make(map[string]Skill, len(sf.Skills)),
		questionByID:       make(map[string]Question, len(qf.Questions)),
		questionsBySkill:   make(map[string][]Question),
		questionsBySubject: make(map[string][]Question),
		skillsBySubject:    make(map[string][]Skill),
	}

	for _, s := range sf.Subjects {
		repo.subjectByID[s.ID] = s
	}
	for _, u := range sf.Units {
		repo.unitByID[u.ID] = u
	}
	for _, sk := range sf.Skills {
		repo.skillByID[sk.ID] = sk
		repo.skillsBySubject[sk.SubjectID] = append(repo.skillsBySubject[sk.SubjectID], sk)
	}
	for _, q := range qf.Questions {
		repo.questionByID[q.ID] = q
		repo.questionsBySkill[q.SkillID] = append(repo.questionsBySkill[q.SkillID], q)
		repo.questionsBySubject[q.SubjectID] = append(repo.questionsBySubject[q.SubjectID], q)
	}
	return repo, nil
}

func readJSON(root *os.Root, name string, target any) error {
	f, err := root.Open(name)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	return json.NewDecoder(f).Decode(target)
}

func (r *Repository) Subjects() []SubjectPlugin { return append([]SubjectPlugin(nil), r.subjects...) }
func (r *Repository) Units() []UnitBlock        { return append([]UnitBlock(nil), r.units...) }
func (r *Repository) Skills() []Skill           { return append([]Skill(nil), r.skills...) }
func (r *Repository) Questions() []Question     { return append([]Question(nil), r.questions...) }
func (r *Repository) Letters() []SecretLetter   { return append([]SecretLetter(nil), r.letters...) }
func (r *Repository) GachaItems() []GachaItem   { return append([]GachaItem(nil), r.gachaItems...) }
func (r *Repository) Subject(id string) (SubjectPlugin, bool) {
	s, ok := r.subjectByID[id]
	return s, ok
}
func (r *Repository) Unit(id string) (UnitBlock, bool)    { u, ok := r.unitByID[id]; return u, ok }
func (r *Repository) Skill(id string) (Skill, bool)       { sk, ok := r.skillByID[id]; return sk, ok }
func (r *Repository) Question(id string) (Question, bool) { q, ok := r.questionByID[id]; return q, ok }
func (r *Repository) ResolveQuestion(id string) (Question, bool) {
	if q, ok := r.questionByID[id]; ok {
		return q, true
	}
	return r.DecodeDynamicQuestion(id)
}
func (r *Repository) QuestionsBySkill(skillID string) []Question {
	return append([]Question(nil), r.questionsBySkill[skillID]...)
}
func (r *Repository) QuestionsBySubject(subjectID string) []Question {
	return append([]Question(nil), r.questionsBySubject[subjectID]...)
}
func (r *Repository) SkillsBySubject(subjectID string) []Skill {
	return append([]Skill(nil), r.skillsBySubject[subjectID]...)
}
