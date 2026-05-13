package synth_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/llm"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/synth"
)

func TestValidate_ValidJSON(t *testing.T) {
	data := []byte(`{
		"title": "Test Feature",
		"summary": "A test feature",
		"problem_statement": "Problem here",
		"desired_outcome": "Better outcome",
		"business_value": "High value",
		"customer_impact": "Positive",
		"technical_scope": ["scope1"],
		"non_goals": [],
		"impacted_components": ["comp1"],
		"dependencies": [],
		"risks": ["risk1"],
		"success_metrics": ["metric1"],
		"milestones": ["m1"],
		"qa_strategy": ["qa1"],
		"open_questions": ["q1"],
		"suggested_priority": "High",
		"suggested_cycle_fit": "Q3",
		"estimated_complexity": "Medium",
		"confidence_score": 0.8,
		"confidence_rationale": "Good evidence",
		"assumptions": ["a1"],
		"labels": ["label1"],
		"teams": ["team1"],
		"important_disagreements": [],
		"source_limitations": []
	}`)

	item, err := synth.Validate(data)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if item.Title != "Test Feature" {
		t.Errorf("expected title 'Test Feature', got %q", item.Title)
	}
	if item.ConfidenceScore != 0.8 {
		t.Errorf("expected confidence 0.8, got %f", item.ConfidenceScore)
	}
}

func TestValidate_InvalidConfidenceScore(t *testing.T) {
	data := []byte(`{
		"title": "Test",
		"confidence_score": 1.5
	}`)
	_, err := synth.Validate(data)
	if err == nil {
		t.Error("expected error for confidence score out of range")
	}
}

func TestValidate_InvalidJSON(t *testing.T) {
	_, err := synth.Validate([]byte("not json"))
	if err == nil {
		t.Error("expected error for invalid JSON")
	}
}

func TestValidate_NilArraysNormalized(t *testing.T) {
	data := []byte(`{
		"title": "T",
		"summary": "S",
		"problem_statement": "",
		"desired_outcome": "",
		"business_value": "",
		"customer_impact": "",
		"suggested_priority": "",
		"suggested_cycle_fit": "",
		"estimated_complexity": "",
		"confidence_score": 0.5,
		"confidence_rationale": ""
	}`)
	item, err := synth.Validate(data)
	if err != nil {
		t.Fatal(err)
	}
	if item.TechnicalScope == nil {
		t.Error("technical_scope should not be nil")
	}
	if item.Risks == nil {
		t.Error("risks should not be nil")
	}
}

func TestExtractJSON_Valid(t *testing.T) {
	raw := `Here is some prose before the JSON.
{"title": "test", "value": 42}
And some prose after.`

	data, ok := synth.ExtractJSON(raw)
	if !ok {
		t.Error("expected to extract JSON")
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
}

func TestExtractJSON_NoJSON(t *testing.T) {
	_, ok := synth.ExtractJSON("No JSON here at all.")
	if ok {
		t.Error("expected no JSON found")
	}
}

func TestBuildPrompt(t *testing.T) {
	input := model.SynthesizerInput{
		Context: model.AgentContextPackage{
			NormalizedText: "Test input text",
		},
		Revisions: []model.AgentRevision{
			{AgentName: "architect", Content: "Architect revision content"},
		},
	}
	skill := model.Skill{
		Name:    "synthesizer",
		Content: "# Role: Synthesizer\n\nMerge all outputs.",
	}

	prompt := synth.BuildPrompt(input, skill)
	if !strings.Contains(prompt, "Test input text") {
		t.Error("prompt should contain input text")
	}
	if !strings.Contains(prompt, "Architect revision content") {
		t.Error("prompt should contain revision content")
	}
	if !strings.Contains(prompt, "Synthesizer") {
		t.Error("prompt should contain skill content")
	}
}

func TestRepair_WithMockClient(t *testing.T) {
	client := llm.NewMockClient()
	// The mock synthesizer returns valid JSON
	data, err := synth.Repair(context.Background(), client, "invalid prose output", "mock")
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Error("expected non-empty repaired JSON")
	}
}
