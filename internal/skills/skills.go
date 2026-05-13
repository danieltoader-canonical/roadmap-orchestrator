package skills

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
)

// FixedAgentNames are the required agent skill files.
var FixedAgentNames = []string{"product_owner", "architect", "developer_a", "developer_b", "qa", "synthesizer"}

// SkillLoader loads agent skill files.
type SkillLoader interface {
	LoadAll(skillsDir string) ([]model.Skill, error)
}

// FSSkillLoader loads skills from the filesystem.
type FSSkillLoader struct{}

// LoadAll loads all skill files from skillsDir, validates them, and returns a sorted list.
func (l *FSSkillLoader) LoadAll(skillsDir string) ([]model.Skill, error) {
	// Verify all fixed agents exist
	for _, name := range FixedAgentNames {
		p := filepath.Join(skillsDir, name+".md")
		if _, err := os.Stat(p); os.IsNotExist(err) {
			return nil, fmt.Errorf("required skill file missing: %s", p)
		}
	}

	// Discover all .md files
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil, fmt.Errorf("read skills dir %s: %w", skillsDir, err)
	}

	seen := map[string]bool{}
	var skillList []model.Skill

	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if strings.ToLower(filepath.Ext(e.Name())) != ".md" {
			continue
		}

		name := strings.TrimSuffix(e.Name(), ".md")
		if seen[name] {
			return nil, fmt.Errorf("duplicate skill name: %s", name)
		}
		seen[name] = true

		path := filepath.Join(skillsDir, e.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, fmt.Errorf("read skill file %s: %w", path, err)
		}

		skill := model.Skill{
			Name:    name,
			Content: string(data),
			Path:    path,
		}

		if err := Validate(skill); err != nil {
			return nil, fmt.Errorf("invalid skill %s: %w", name, err)
		}

		skillList = append(skillList, skill)
	}

	sort.Slice(skillList, func(i, j int) bool {
		return skillList[i].Name < skillList[j].Name
	})

	return skillList, nil
}

// Validate checks that a skill file is well-formed.
func Validate(skill model.Skill) error {
	if strings.TrimSpace(skill.Content) == "" {
		return fmt.Errorf("skill %s is empty", skill.Name)
	}
	// Must have a markdown heading
	lines := strings.Split(skill.Content, "\n")
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "# ") {
			return nil
		}
	}
	return fmt.Errorf("skill %s must have a top-level heading (# ...)", skill.Name)
}

// GetByName returns the skill with the given name, or error if not found.
func GetByName(skills []model.Skill, name string) (model.Skill, error) {
	for _, s := range skills {
		if s.Name == name {
			return s, nil
		}
	}
	return model.Skill{}, fmt.Errorf("skill not found: %s", name)
}
