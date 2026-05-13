package agents_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/agents"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/config"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/llm"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/skills"
)

func makeSkillsDir(t *testing.T) []model.Skill {
	t.Helper()
	dir := t.TempDir()
	for _, name := range skills.FixedAgentNames {
		content := "# Role: " + name + "\n\nAnalyze the input from your perspective."
		if err := os.WriteFile(filepath.Join(dir, name+".md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	loader := &skills.FSSkillLoader{}
	skillList, err := loader.LoadAll(dir)
	if err != nil {
		t.Fatal(err)
	}
	return skillList
}

func TestRunPipeline_MockMode(t *testing.T) {
	skillList := makeSkillsDir(t)
	client := llm.NewMockClient()

	cfg := &config.Config{
		ReviewMode:            "summary",
		MaxCritiquesPerReview: 3,
		Deterministic:         true,
		RetryStrategy:         "same-model",
		ResolvedModel:         "mock",
		ResolvedReviewModel:   "mock",
		AgentTimeout:          60 * 1000000000, // 60s
	}
	// Only use 2 agents for speed
	cfg.AgentFilter = []string{"product_owner", "architect"}

	pkg := model.AgentContextPackage{
		NormalizedText: "Improve patch rollout visibility with a dashboard and alerts.",
	}

	result, err := agents.RunPipeline(context.Background(), cfg, pkg, skillList, client)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Drafts) != 2 {
		t.Errorf("expected 2 drafts, got %d", len(result.Drafts))
	}
	if _, ok := result.Drafts["product_owner"]; !ok {
		t.Error("expected draft from product_owner")
	}
	if _, ok := result.Drafts["architect"]; !ok {
		t.Error("expected draft from architect")
	}

	// With 2 agents, expect 2 reviews (each reviews the other)
	if len(result.Reviews) != 2 {
		t.Errorf("expected 2 reviews, got %d", len(result.Reviews))
	}

	if len(result.Revisions) != 2 {
		t.Errorf("expected 2 revisions, got %d", len(result.Revisions))
	}
}

func TestRunPipeline_FullReviewMode(t *testing.T) {
	skillList := makeSkillsDir(t)
	client := llm.NewMockClient()

	cfg := &config.Config{
		ReviewMode:            "full",
		MaxCritiquesPerReview: 5,
		Deterministic:         true,
		RetryStrategy:         "none",
		ResolvedModel:         "mock",
		ResolvedReviewModel:   "mock",
		AgentFilter:           []string{"product_owner", "qa"},
		AgentTimeout:          60 * 1000000000,
	}

	pkg := model.AgentContextPackage{
		NormalizedText: "Add alerting for patch failures.",
	}

	result, err := agents.RunPipeline(context.Background(), cfg, pkg, skillList, client)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Drafts) != 2 {
		t.Errorf("expected 2 drafts, got %d", len(result.Drafts))
	}
}
