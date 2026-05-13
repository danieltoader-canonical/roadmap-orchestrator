package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
)

// LLMClient is the interface all LLM backends implement.
type LLMClient interface {
	Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error)
}

// CompletionRequest is a single LLM call request.
type CompletionRequest struct {
	Prompt      string
	Model       string
	Temperature float64
	MaxTokens   int
	Metadata    map[string]string
}

// CompletionResponse is the result from a single LLM call.
type CompletionResponse struct {
	Content    string
	Model      string
	TokenUsage model.TokenUsage
}

// OpenAIClient calls any OpenAI-compatible API.
type OpenAIClient struct {
	APIKey       string
	BaseURL      string
	ExtraHeaders map[string]string
	HTTPClient   *http.Client
}

// NewOpenAIClient creates a new OpenAIClient.
func NewOpenAIClient(apiKey, baseURL string) *OpenAIClient {
	client := &OpenAIClient{
		APIKey:  apiKey,
		BaseURL: strings.TrimRight(baseURL, "/"),
		HTTPClient: &http.Client{
			Timeout: 5 * time.Minute,
		},
		ExtraHeaders: map[string]string{},
	}
	// GitHub Copilot API requires additional headers to identify the integration.
	if strings.Contains(baseURL, "githubcopilot.com") {
		client.ExtraHeaders["editor-version"] = "roadmapai/0.1.0"
		client.ExtraHeaders["editor-plugin-version"] = "roadmapai/0.1.0"
		client.ExtraHeaders["Copilot-Integration-Id"] = "vscode-chat"
	}
	return client
}

type openAIRequest struct {
	Model       string          `json:"model"`
	Messages    []openAIMessage `json:"messages"`
	Temperature float64         `json:"temperature"`
	MaxTokens   int             `json:"max_tokens,omitempty"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponse struct {
	ID      string `json:"id"`
	Model   string `json:"model"`
	Choices []struct {
		Message openAIMessage `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
		Type    string `json:"type"`
	} `json:"error,omitempty"`
}

// Complete sends a chat completion request to the OpenAI-compatible API.
func (c *OpenAIClient) Complete(ctx context.Context, req CompletionRequest) (CompletionResponse, error) {
	payload := openAIRequest{
		Model: req.Model,
		Messages: []openAIMessage{
			{Role: "user", Content: req.Prompt},
		},
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		return CompletionResponse{}, fmt.Errorf("marshal request: %w", err)
	}

	url := c.BaseURL + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return CompletionResponse{}, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+c.APIKey)
	for k, v := range c.ExtraHeaders {
		httpReq.Header.Set(k, v)
	}

	resp, err := c.HTTPClient.Do(httpReq)
	if err != nil {
		return CompletionResponse{}, fmt.Errorf("http request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return CompletionResponse{}, fmt.Errorf("read response: %w", err)
	}

	var oaiResp openAIResponse
	if err := json.Unmarshal(respBody, &oaiResp); err != nil {
		return CompletionResponse{}, fmt.Errorf("unmarshal response: %w", err)
	}

	if oaiResp.Error != nil {
		return CompletionResponse{}, fmt.Errorf("api error (%s): %s", oaiResp.Error.Type, oaiResp.Error.Message)
	}

	if resp.StatusCode != http.StatusOK {
		return CompletionResponse{}, fmt.Errorf("api returned status %d: %s", resp.StatusCode, string(respBody))
	}

	if len(oaiResp.Choices) == 0 {
		return CompletionResponse{}, fmt.Errorf("no choices in response")
	}

	return CompletionResponse{
		Content: oaiResp.Choices[0].Message.Content,
		Model:   oaiResp.Model,
		TokenUsage: model.TokenUsage{
			PromptTokens:     oaiResp.Usage.PromptTokens,
			CompletionTokens: oaiResp.Usage.CompletionTokens,
			TotalTokens:      oaiResp.Usage.TotalTokens,
		},
	}, nil
}

// MockClient returns deterministic placeholder responses without network calls.
type MockClient struct{}

// NewMockClient creates a new MockClient.
func NewMockClient() *MockClient {
	return &MockClient{}
}

// Complete returns a deterministic mock response.
func (m *MockClient) Complete(_ context.Context, req CompletionRequest) (CompletionResponse, error) {
	agent := req.Metadata["agent"]
	phase := req.Metadata["phase"]

	var content string
	switch phase {
	case "synthesizer":
		content = mockSynthesizerJSON()
	case "draft":
		content = fmt.Sprintf("[MOCK] Draft from %s.\n\n## Summary\nThis is a mock draft.\n\n## Findings\n- Mock finding 1\n- Mock finding 2\n\n## Risks\n- Mock risk\n\n## Assumptions\n- Mock assumption\n\n## Open Questions\n- Mock question\n\n## Recommendations\n- Mock recommendation", agent)
	case "review":
		reviewed := req.Metadata["reviewed_agent"]
		content = fmt.Sprintf("[MOCK] Review by %s of %s.\n\n## Critiques\n1. Mock critique 1\n2. Mock critique 2\n\n## Recommendations\n- Mock recommendation\n\n## Missing Risks\n- None identified in mock mode", agent, reviewed)
	case "revision":
		content = fmt.Sprintf("[MOCK] Revision from %s.\n\n## Summary\nThis is a mock revision.\n\n## Findings\n- Mock finding 1 (revised)\n- Mock finding 2 (revised)\n\n## Risks\n- Mock risk (reviewed)\n\n## Assumptions\n- Mock assumption (confirmed)\n\n## Open Questions\n- Mock question (addressed)\n\n## Recommendations\n- Mock recommendation (final)", agent)
	case "repair":
		content = mockSynthesizerJSON()
	case "summarize":
		content = fmt.Sprintf("[MOCK] Summary from %s: This is a 200-word mock summary of the draft.", agent)
	default:
		content = fmt.Sprintf("[MOCK] Response for agent=%s phase=%s", agent, phase)
	}

	return CompletionResponse{
		Content: content,
		Model:   "mock",
		TokenUsage: model.TokenUsage{
			PromptTokens:     100,
			CompletionTokens: 200,
			TotalTokens:      300,
		},
	}, nil
}

// mockSynthesizerJSON returns a valid RoadmapItem JSON for mock mode.
func mockSynthesizerJSON() string {
	return `{
  "title": "[MOCK] Improve Patch Rollout Visibility",
  "summary": "[MOCK] Add a dashboard and alerting system to provide real-time visibility into patch rollout status across the fleet.",
  "problem_statement": "[MOCK] PMs and engineers currently have no visibility into patch rollout status without manually digging through logs.",
  "desired_outcome": "[MOCK] A dashboard or enhanced CLI showing rollout status per environment with automated alerts for stalls and errors.",
  "business_value": "[MOCK] Reduces time-to-detect rollout failures from hours to minutes, improving SLA compliance and engineering confidence.",
  "customer_impact": "[MOCK] Faster incident response and reduced customer-facing downtime during patch rollouts.",
  "technical_scope": ["Status aggregation service", "Dashboard UI or CLI extension", "Alert/notification integration", "Jenkins and k8s pipeline integration"],
  "non_goals": ["Historical rollout analytics beyond current cycle", "Full observability platform rebuild", "Replacing existing deployment tooling"],
  "impacted_components": ["Jenkins pipeline", "Kubernetes deployment controller", "Monitoring/alerting stack", "Existing CLI tooling"],
  "dependencies": ["Jenkins API access", "Kubernetes API access", "Notification service (email/Slack)"],
  "risks": ["Real-time status may have latency limitations", "Jenkins API rate limits could affect polling frequency", "Ownership ambiguity between Infra and Product teams"],
  "success_metrics": ["Rollout status visible within 5 minutes of deployment start", "Alert fires within 2 minutes of stall or error threshold breach", "Zero manual log-diving for rollout status during normal operations"],
  "milestones": ["Sprint 1: Status aggregation API + basic CLI output", "Sprint 2: Dashboard UI or enhanced CLI view", "Sprint 3: Alerting integration and testing"],
  "qa_strategy": ["Integration tests against Jenkins and k8s staging APIs", "Alert threshold unit tests", "Load test status polling under peak deployment conditions"],
  "open_questions": ["Web dashboard vs CLI enhancement?", "Who owns this — Infra or Product?", "Real-time vs 5-minute lag SLA?", "Historical data requirements?"],
  "suggested_priority": "High",
  "suggested_cycle_fit": "Q3",
  "estimated_complexity": "Medium (2-3 sprints)",
  "confidence_score": 0.72,
  "confidence_rationale": "[MOCK] Moderate confidence. Source material is clear on the problem but ambiguous on ownership and delivery approach.",
  "assumptions": ["Jenkins and k8s APIs are accessible from the status service", "Existing alerting infrastructure can be extended", "Team capacity allows 2-3 sprint delivery"],
  "labels": ["observability", "devops", "patch-management"],
  "teams": ["Infra", "Product"],
  "important_disagreements": ["Ownership: Infra team vs Product team unresolved", "Delivery format: web dashboard vs CLI enhancement unresolved"],
  "source_limitations": ["Source material is rough planning notes without confirmed stakeholder sign-off", "No user research or usage data provided"]
}`
}
