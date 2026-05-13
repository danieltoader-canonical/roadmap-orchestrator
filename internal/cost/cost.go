package cost

import (
	"strings"
)

// modelPricing maps model names to cost per 1M tokens (blended input+output estimate).
// GitHub Copilot models are $0 (included in subscription).
var modelPricing = map[string]float64{
	// GitHub Copilot — all $0 (included in subscription)
	"gpt-4o-mini":             0.0,
	"gpt-4o":                  0.0,
	"gpt-4o-mini-2024-07-18":  0.0,
	"gpt-4o-2024-11-20":       0.0,
	"gpt-4o-2024-08-06":       0.0,
	"gpt-4.1":                 0.0,
	"gpt-4.1-2025-04-14":      0.0,
	"gpt-5.4":                 0.0,
	"gpt-5.4-mini":            0.0,
	"gpt-5-mini":              0.0,
	"gpt-5.2":                 0.0,
	"gpt-5.2-codex":           0.0,
	"gpt-5.3-codex":           0.0,
	"claude-opus-4.6":         0.0,
	"claude-sonnet-4.6":       0.0,
	"claude-opus-4.5":         0.0,
	"claude-sonnet-4.5":       0.0,
	"claude-haiku-4.5":        0.0,
	"gemini-2.5-pro":          0.0,
	// OpenAI direct (cost per 1M tokens)
	"gpt-4-turbo":             30.0,
	"gpt-4":                   60.0,
	"gpt-3.5-turbo":           2.0,
	"openai/gpt-4o-mini":      0.60,
	"openai/gpt-4o":           15.0,
	// Anthropic Claude direct
	"claude-3-haiku-20240307":    1.25,
	"claude-3-5-haiku-20241022":  1.25,
	"claude-3-sonnet-20240229":   15.0,
	"claude-3-5-sonnet-20241022": 15.0,
	"claude-3-5-sonnet-20240620": 15.0,
	"claude-3-opus-20240229":     75.0,
	// Anthropic via OpenRouter
	"anthropic/claude-3-haiku":    1.25,
	"anthropic/claude-3-5-haiku":  1.25,
	"anthropic/claude-3-sonnet":   15.0,
	"anthropic/claude-3-5-sonnet": 15.0,
	"anthropic/claude-3-opus":     75.0,
	"anthropic/claude-sonnet-4-5": 15.0,
	"anthropic/claude-opus-4-5":   75.0,
}

// CostEstimate holds token and cost estimates for a run.
type CostEstimate struct {
	EstimatedInputTokens  int
	EstimatedOutputTokens int
	EstimatedTotalTokens  int
	EstimatedCostUSD      *float64
	PricingKnown          bool
	ModelPricing          map[string]float64
}

// EstimateTokens estimates the token count of text using a simple heuristic.
// 1 token ≈ 0.75 words, or equivalently, words * 1.33.
func EstimateTokens(text string) int {
	words := len(strings.Fields(text))
	return int(float64(words) * 1.33)
}

// EstimateRunCost estimates total tokens and cost for a complete run.
func EstimateRunCost(inputText string, numAgents int, reviewMode string, maxCritiques int, modelName string) CostEstimate {
	inputTokens := EstimateTokens(inputText)

	// Draft phase: each agent gets full input + skill prompt (~500 tokens) → ~800 token output each
	draftInputTokens := (inputTokens + 500) * numAgents
	draftOutputTokens := 800 * numAgents

	// Review phase: each agent reviews every other
	numReviews := numAgents * (numAgents - 1)
	reviewInputSize := inputTokens
	if reviewMode == "summary" {
		reviewInputSize = 200 // summarized to ~200 tokens
	}
	reviewInputTokens := (reviewInputSize + 300) * numReviews // +300 for review prompt
	reviewOutputTokens := (maxCritiques * 100) * numReviews   // ~100 tokens per critique

	// Revision phase: each agent gets original draft + reviews → ~900 token output
	revisionInputTokens := (draftOutputTokens/numAgents + reviewOutputTokens/numReviews*numAgents + 300) * numAgents
	revisionOutputTokens := 900 * numAgents

	// Synthesizer: all revisions + prompt
	synthInputTokens := revisionOutputTokens + 500
	synthOutputTokens := 600

	totalInput := draftInputTokens + reviewInputTokens + revisionInputTokens + synthInputTokens
	totalOutput := draftOutputTokens + reviewOutputTokens + revisionOutputTokens + synthOutputTokens
	total := totalInput + totalOutput

	est := CostEstimate{
		EstimatedInputTokens:  totalInput,
		EstimatedOutputTokens: totalOutput,
		EstimatedTotalTokens:  total,
		ModelPricing:          modelPricing,
	}

	if price, ok := modelPricing[modelName]; ok {
		cost := float64(total) / 1_000_000.0 * price
		est.EstimatedCostUSD = &cost
		est.PricingKnown = true
	}

	return est
}
