package llm_test

import (
	"context"
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/llm"
)

func TestMockClient_Draft(t *testing.T) {
	client := llm.NewMockClient()
	resp, err := client.Complete(context.Background(), llm.CompletionRequest{
		Prompt: "test",
		Model:  "mock",
		Metadata: map[string]string{
			"agent": "product_owner",
			"phase": "draft",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content == "" {
		t.Error("expected non-empty response")
	}
	if resp.TokenUsage.TotalTokens == 0 {
		t.Error("expected non-zero token usage")
	}
}

func TestMockClient_Synthesizer(t *testing.T) {
	client := llm.NewMockClient()
	resp, err := client.Complete(context.Background(), llm.CompletionRequest{
		Prompt: "synthesize",
		Model:  "mock",
		Metadata: map[string]string{
			"agent": "synthesizer",
			"phase": "synthesizer",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Synthesizer should return valid JSON
	if resp.Content == "" {
		t.Error("expected synthesizer content")
	}
	// Should contain JSON fields
	if len(resp.Content) < 100 {
		t.Errorf("synthesizer JSON too short: %d chars", len(resp.Content))
	}
}

func TestMockClient_Review(t *testing.T) {
	client := llm.NewMockClient()
	resp, err := client.Complete(context.Background(), llm.CompletionRequest{
		Prompt: "review",
		Model:  "mock",
		Metadata: map[string]string{
			"agent":          "architect",
			"reviewed_agent": "product_owner",
			"phase":          "review",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content == "" {
		t.Error("expected review content")
	}
}

func TestMockClient_Revision(t *testing.T) {
	client := llm.NewMockClient()
	resp, err := client.Complete(context.Background(), llm.CompletionRequest{
		Prompt: "revise",
		Model:  "mock",
		Metadata: map[string]string{
			"agent": "developer_a",
			"phase": "revision",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Content == "" {
		t.Error("expected revision content")
	}
}

func TestNewOpenAIClient(t *testing.T) {
	c := llm.NewOpenAIClient("sk-test", "https://api.openai.com/v1")
	if c == nil {
		t.Error("expected non-nil client")
	}
}
