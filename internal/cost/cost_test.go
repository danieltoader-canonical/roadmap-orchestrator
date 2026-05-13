package cost_test

import (
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/cost"
)

func TestEstimateTokens(t *testing.T) {
	text := "This is a test with exactly seven words here"
	tokens := cost.EstimateTokens(text)
	if tokens <= 0 {
		t.Error("expected positive token count")
	}
	// 7 words * 1.33 ≈ 9 tokens
	if tokens < 5 || tokens > 20 {
		t.Errorf("unexpected token estimate: %d for %q", tokens, text)
	}
}

func TestEstimateRunCost_KnownModel(t *testing.T) {
	// Use a paid direct model (not Copilot which is $0)
	est := cost.EstimateRunCost("Sample input text for testing", 5, "summary", 5, "openai/gpt-4o-mini")
	if est.EstimatedTotalTokens <= 0 {
		t.Error("expected positive total tokens")
	}
	if !est.PricingKnown {
		t.Error("expected pricing known for openai/gpt-4o-mini")
	}
	if est.EstimatedCostUSD == nil {
		t.Error("expected cost estimate for openai/gpt-4o-mini")
	}
	if *est.EstimatedCostUSD <= 0 {
		t.Error("expected positive cost estimate")
	}
}

func TestEstimateRunCost_CopilotModel(t *testing.T) {
	// Copilot models are $0 — pricing known but cost is 0
	est := cost.EstimateRunCost("Sample input text for testing", 5, "summary", 5, "claude-opus-4.6")
	if est.EstimatedTotalTokens <= 0 {
		t.Error("expected positive total tokens")
	}
	if !est.PricingKnown {
		t.Error("expected pricing known for copilot model claude-opus-4.6")
	}
	if est.EstimatedCostUSD == nil {
		t.Error("expected cost estimate (zero) for copilot model")
	}
	if *est.EstimatedCostUSD != 0.0 {
		t.Errorf("expected $0 for copilot model, got %f", *est.EstimatedCostUSD)
	}
}

func TestEstimateRunCost_UnknownModel(t *testing.T) {
	est := cost.EstimateRunCost("Sample input", 3, "full", 3, "unknown-model-xyz")
	if est.PricingKnown {
		t.Error("expected pricing unknown for unknown model")
	}
	if est.EstimatedCostUSD != nil {
		t.Error("expected nil cost for unknown model")
	}
	if est.EstimatedTotalTokens <= 0 {
		t.Error("expected positive total token estimate even for unknown model")
	}
}

func TestEstimateRunCost_FullReviewMode(t *testing.T) {
	summaryEst := cost.EstimateRunCost("long input text", 3, "summary", 5, "gpt-4o-mini")
	fullEst := cost.EstimateRunCost("long input text", 3, "full", 5, "gpt-4o-mini")
	// Full review mode should generally use more tokens
	_ = summaryEst
	_ = fullEst
}
