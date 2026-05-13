package output_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/output"
)

func TestCreateRunDir(t *testing.T) {
	base := t.TempDir()
	dir, err := output.CreateRunDir(base, "CSS-00000")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		t.Error("run dir should exist")
	}
	if !strings.Contains(filepath.Base(dir), "run-") {
		t.Errorf("run dir should start with run-, got: %s", filepath.Base(dir))
	}
}

func TestWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.json")
	data := []byte(`{"key": "value"}`)

	if err := output.WriteAtomic(path, data); err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Error("file content mismatch")
	}
}

func TestWriteArtifacts(t *testing.T) {
	dir := t.TempDir()
	runDir := filepath.Join(dir, "run-test")
	os.MkdirAll(runDir, 0o755)

	item := &model.RoadmapItem{
		Title:                  "Test Feature",
		Summary:                "Test summary",
		ProblemStatement:       "Test problem",
		DesiredOutcome:         "Test outcome",
		BusinessValue:          "High",
		CustomerImpact:         "Positive",
		TechnicalScope:         []string{"scope1"},
		NonGoals:               []string{},
		ImpactedComponents:     []string{},
		Dependencies:           []string{},
		Risks:                  []string{"risk1"},
		SuccessMetrics:         []string{},
		Milestones:             []string{},
		QAStrategy:             []string{},
		OpenQuestions:          []string{},
		SuggestedPriority:      "High",
		SuggestedCycleFit:      "Q3",
		EstimatedComplexity:    "Medium",
		ConfidenceScore:        0.75,
		ConfidenceRationale:    "Good evidence",
		Assumptions:            []string{},
		Labels:                 []string{},
		Teams:                  []string{},
		ImportantDisagreements: []string{},
		SourceLimitations:      []string{},
	}

	meta := &model.RunMetadata{
		RunID:   "run-123",
		Status:  "success",
		Version: "0.1.0",
		TokenUsage: model.TokenUsageSummary{
			ByPhase: map[string]int{},
		},
		Timing: model.TimingSummary{
			ByPhaseMs: map[string]int64{},
		},
	}

	if err := output.WriteArtifacts(runDir, item, meta, "notes content", nil); err != nil {
		t.Fatal(err)
	}

	// Check all files exist
	for _, fname := range []string{"roadmap_item.json", "metadata.json", "roadmap_item.md", "notes.md"} {
		p := filepath.Join(runDir, fname)
		if _, err := os.Stat(p); os.IsNotExist(err) {
			t.Errorf("expected file %s to exist", fname)
		}
	}

	// Validate JSON can be parsed
	data, _ := os.ReadFile(filepath.Join(runDir, "roadmap_item.json"))
	var parsed model.RoadmapItem
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Errorf("roadmap_item.json should be valid JSON: %v", err)
	}
}

func TestRenderJiraMarkdown(t *testing.T) {
	item := &model.RoadmapItem{
		Title:               "Test Feature",
		Summary:             "Test summary",
		ProblemStatement:    "Test problem",
		DesiredOutcome:      "Better outcome",
		BusinessValue:       "High ROI",
		CustomerImpact:      "Improved UX",
		TechnicalScope:      []string{"Backend API", "Frontend UI"},
		NonGoals:            []string{"Rewrite DB"},
		Risks:               []string{"Timeline risk"},
		SuccessMetrics:      []string{"metric1"},
		SuggestedPriority:   "High",
		SuggestedCycleFit:   "Q3",
		EstimatedComplexity: "Medium",
		ConfidenceScore:     0.8,
		ConfidenceRationale: "Good evidence",
		Labels:              []string{"backend", "ui"},
		Teams:               []string{"Infra"},
	}

	md := output.RenderJiraMarkdown(item, nil)

	checks := []string{
		"# Test Feature",
		"## Problem Statement",
		"## Business Value",
		"## Technical Scope",
		"- Backend API",
		"## Risks",
		"- Timeline risk",
		"**Priority:** High",
		"**Score:** 80%",
		"Labels",
		"backend  |  ui",
	}

	for _, check := range checks {
		if !strings.Contains(md, check) {
			t.Errorf("markdown should contain %q", check)
		}
	}
}
