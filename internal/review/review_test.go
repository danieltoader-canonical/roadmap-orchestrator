package review_test

import (
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/review"
)

func TestAggregate_Basic(t *testing.T) {
	reviews := []model.AgentReview{
		{
			Reviewer:      "architect",
			ReviewedAgent: "product_owner",
			Content:       "Review content",
			Critiques:     []string{"Critique A", "Critique B"},
		},
		{
			Reviewer:      "developer_a",
			ReviewedAgent: "product_owner",
			Content:       "More review",
			Critiques:     []string{"Critique C", "Critique A"}, // duplicate
		},
	}

	summary := review.Aggregate(reviews, "product_owner", 5)
	if summary.TargetAgent != "product_owner" {
		t.Error("unexpected target agent")
	}
	// "Critique A" appears twice — should be deduplicated
	if len(summary.TopCritiques) != 3 {
		t.Errorf("expected 3 unique critiques, got %d: %v", len(summary.TopCritiques), summary.TopCritiques)
	}
}

func TestAggregate_MaxCritiques(t *testing.T) {
	reviews := []model.AgentReview{
		{
			Reviewer:      "qa",
			ReviewedAgent: "developer_a",
			Critiques:     []string{"C1", "C2", "C3", "C4", "C5", "C6", "C7"},
		},
	}

	summary := review.Aggregate(reviews, "developer_a", 3)
	if len(summary.TopCritiques) > 3 {
		t.Errorf("expected max 3 critiques, got %d", len(summary.TopCritiques))
	}
}

func TestAggregate_NoReviews(t *testing.T) {
	summary := review.Aggregate(nil, "architect", 5)
	if summary.TargetAgent != "architect" {
		t.Error("expected target agent set even with no reviews")
	}
	if len(summary.TopCritiques) != 0 {
		t.Error("expected empty critiques with no reviews")
	}
}

func TestParseCritiques(t *testing.T) {
	content := `## Critiques
1. First critique here
2. Second critique here
- Bullet point critique

## Other
Some other section`

	critiques := review.ParseCritiques(content)
	if len(critiques) < 2 {
		t.Errorf("expected at least 2 critiques, got %d: %v", len(critiques), critiques)
	}
}
