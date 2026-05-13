package skills_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/skills"
)

func createSkillsDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range skills.FixedAgentNames {
		content := "# Role: " + name + "\n\nThis is the skill for " + name + "."
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestFSSkillLoader_LoadAll_Success(t *testing.T) {
	dir := createSkillsDir(t)
	loader := &skills.FSSkillLoader{}
	skillList, err := loader.LoadAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(skillList) != len(skills.FixedAgentNames) {
		t.Errorf("expected %d skills, got %d", len(skills.FixedAgentNames), len(skillList))
	}
}

func TestFSSkillLoader_LoadAll_MissingRequired(t *testing.T) {
	dir := t.TempDir()
	// Only create some skills, not all
	os.WriteFile(filepath.Join(dir, "architect.md"), []byte("# Role: Architect\n\nContent."), 0o644)

	loader := &skills.FSSkillLoader{}
	_, err := loader.LoadAll(dir)
	if err == nil {
		t.Error("expected error for missing required skills")
	}
}

func TestFSSkillLoader_LoadAll_Sorted(t *testing.T) {
	dir := createSkillsDir(t)
	loader := &skills.FSSkillLoader{}
	skillList, err := loader.LoadAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 1; i < len(skillList); i++ {
		if skillList[i-1].Name >= skillList[i].Name {
			t.Error("skills should be sorted by name")
		}
	}
}

func TestValidate_Valid(t *testing.T) {
	skill := model.Skill{
		Name:    "test",
		Content: "# Role: Test Agent\n\nSome content.",
	}
	if err := skills.Validate(skill); err != nil {
		t.Errorf("expected valid skill, got: %v", err)
	}
}

func TestValidate_Empty(t *testing.T) {
	skill := model.Skill{Name: "test", Content: "  "}
	if err := skills.Validate(skill); err == nil {
		t.Error("expected error for empty skill")
	}
}

func TestValidate_NoHeading(t *testing.T) {
	skill := model.Skill{Name: "test", Content: "Just some text without a heading."}
	if err := skills.Validate(skill); err == nil {
		t.Error("expected error for skill without heading")
	}
}

func TestGetByName(t *testing.T) {
	list := []model.Skill{
		{Name: "alpha", Content: "# Alpha\n\nContent."},
		{Name: "beta", Content: "# Beta\n\nContent."},
	}
	s, err := skills.GetByName(list, "beta")
	if err != nil {
		t.Fatal(err)
	}
	if s.Name != "beta" {
		t.Error("expected beta skill")
	}

	_, err = skills.GetByName(list, "gamma")
	if err == nil {
		t.Error("expected error for missing skill")
	}
}
