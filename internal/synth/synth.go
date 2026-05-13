package synth

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/llm"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
)

const schemaContract = `{"title":"","summary":"","problem_statement":"","desired_outcome":"","business_value":"","customer_impact":"","technical_scope":[],"non_goals":[],"impacted_components":[],"dependencies":[],"risks":[],"success_metrics":[],"milestones":[],"qa_strategy":[],"open_questions":[],"suggested_priority":"","suggested_cycle_fit":"","estimated_complexity":"","confidence_score":0.0,"confidence_rationale":"","assumptions":[],"labels":[],"teams":[],"important_disagreements":[],"source_limitations":[]}`

// BuildPrompt assembles the synthesizer prompt from the pipeline inputs and skill file.
func BuildPrompt(input model.SynthesizerInput, skill model.Skill) string {
	var sb strings.Builder

	sb.WriteString(skill.Content)
	sb.WriteString("\n\n---\n\n")
	sb.WriteString("## Original Input\n\n")
	if input.Context.WasSummarized {
		sb.WriteString(input.Context.SummarizedText)
	} else {
		sb.WriteString(input.Context.NormalizedText)
	}
	sb.WriteString("\n\n---\n\n")

	if len(input.Revisions) > 0 {
		sb.WriteString("## Agent Revisions\n\n")
		for _, rev := range input.Revisions {
			sb.WriteString(fmt.Sprintf("### %s\n\n%s\n\n", rev.AgentName, rev.Content))
		}
	}

	if len(input.ReviewSummaries) > 0 {
		sb.WriteString("## Review Summaries\n\n")
		for _, rs := range input.ReviewSummaries {
			sb.WriteString(fmt.Sprintf("### Reviews of %s\n\n", rs.TargetAgent))
			for _, c := range rs.TopCritiques {
				sb.WriteString(fmt.Sprintf("- %s\n", c))
			}
			sb.WriteString("\n")
		}
	}

	if len(input.Disagreements) > 0 {
		sb.WriteString("## Important Disagreements\n\n")
		for _, d := range input.Disagreements {
			sb.WriteString(fmt.Sprintf("- %s\n", d))
		}
		sb.WriteString("\n")
	}

	sb.WriteString("---\n\n")
	sb.WriteString("Return ONLY valid JSON conforming exactly to this schema. No markdown fences, no prose:\n\n")
	sc := input.SchemaContract
	if sc == "" {
		sc = schemaContract
	}
	sb.WriteString(sc)
	sb.WriteString("\n")

	return sb.String()
}

// BuildPostQAPrompt builds a prompt for the post-QA re-synthesis step.
// It takes the current roadmap item and QA meeting answers, then asks the LLM
// to produce an improved roadmap item that incorporates the answers, resolves
// open questions, and raises the confidence score where the answers reduce uncertainty.
func BuildPostQAPrompt(item *model.RoadmapItem, qa *model.QAOutputPayload) string {
	var sb strings.Builder

	sb.WriteString(`You are a senior engineering analyst finalising a roadmap epic.
You are given:
1. A structured roadmap item in JSON form (produced by an earlier synthesis step).
2. The transcript of a QA meeting in which specialist agents answered the open questions.

Your job is to produce an IMPROVED version of the roadmap item JSON by:
- Incorporating factual answers into the relevant fields (e.g. resolved risks, clarified scope).
- Removing open questions that have been fully answered (move resolution into the affected field).
- Keeping open questions that remain genuinely unresolved.
- Raising confidence_score if the answers reduced uncertainty (justify in confidence_rationale).
- Do NOT remove or shrink any important scope, risks, or milestones — only improve/clarify.

`)

	// Emit the current roadmap item as JSON
	itemJSON, _ := json.MarshalIndent(item, "", "  ")
	sb.WriteString("## Current Roadmap Item JSON\n\n```json\n")
	sb.Write(itemJSON)
	sb.WriteString("\n```\n\n")

	// Emit QA answers grouped by question
	if qa != nil && len(qa.Answers) > 0 {
		sb.WriteString("## QA Meeting Transcript\n\n")
		byQuestion := map[string][]model.QAAnswer{}
		order := []string{}
		for _, a := range qa.Answers {
			if _, seen := byQuestion[a.Question]; !seen {
				order = append(order, a.Question)
			}
			byQuestion[a.Question] = append(byQuestion[a.Question], a)
		}
		for i, q := range order {
			sb.WriteString(fmt.Sprintf("### Q%d. %s\n\n", i+1, q))
			for _, a := range byQuestion[q] {
				sb.WriteString(fmt.Sprintf("**%s:** %s\n\n", a.Agent, a.Answer))
			}
		}
	}

	sb.WriteString("---\n\n")
	sb.WriteString("Return ONLY valid JSON conforming exactly to this schema. No markdown fences, no prose:\n\n")
	sb.WriteString(schemaContract)
	sb.WriteString("\n")

	return sb.String()
}

func Validate(data []byte) (*model.RoadmapItem, error) {
	var item model.RoadmapItem
	if err := json.Unmarshal(data, &item); err != nil {
		return nil, fmt.Errorf("invalid JSON: %w", err)
	}

	if item.ConfidenceScore < 0 || item.ConfidenceScore > 1 {
		return nil, fmt.Errorf("confidence_score %f out of range [0,1]", item.ConfidenceScore)
	}

	// Ensure all array fields are non-nil
	item = normalizeArrays(item)

	return &item, nil
}

// normalizeArrays replaces nil slices with empty slices for consistent JSON output.
func normalizeArrays(item model.RoadmapItem) model.RoadmapItem {
	if item.TechnicalScope == nil {
		item.TechnicalScope = []string{}
	}
	if item.NonGoals == nil {
		item.NonGoals = []string{}
	}
	if item.ImpactedComponents == nil {
		item.ImpactedComponents = []string{}
	}
	if item.Dependencies == nil {
		item.Dependencies = []string{}
	}
	if item.Risks == nil {
		item.Risks = []string{}
	}
	if item.SuccessMetrics == nil {
		item.SuccessMetrics = []string{}
	}
	if item.Milestones == nil {
		item.Milestones = []string{}
	}
	if item.QAStrategy == nil {
		item.QAStrategy = []string{}
	}
	if item.OpenQuestions == nil {
		item.OpenQuestions = []string{}
	}
	if item.Assumptions == nil {
		item.Assumptions = []string{}
	}
	if item.Labels == nil {
		item.Labels = []string{}
	}
	if item.Teams == nil {
		item.Teams = []string{}
	}
	if item.ImportantDisagreements == nil {
		item.ImportantDisagreements = []string{}
	}
	if item.SourceLimitations == nil {
		item.SourceLimitations = []string{}
	}
	return item
}

// ExtractJSON tries to find a JSON object in a prose response.
func ExtractJSON(raw string) ([]byte, bool) {
	// Find first { and last }
	start := strings.Index(raw, "{")
	end := strings.LastIndex(raw, "}")
	if start == -1 || end == -1 || end <= start {
		return nil, false
	}
	candidate := raw[start : end+1]
	// Quick validation
	var check map[string]any
	if err := json.Unmarshal([]byte(candidate), &check); err != nil {
		return nil, false
	}
	return []byte(candidate), true
}

// Repair retries synthesis with a stricter prompt to fix invalid JSON.
func Repair(ctx context.Context, client llm.LLMClient, raw string, modelName string) ([]byte, error) {
	prompt := fmt.Sprintf(`The following text should be a JSON object conforming to the roadmap item schema, but it is invalid or contains extra text.

Extract and return ONLY the JSON object. No markdown, no explanation, no code fences.

Required schema:
%s

Input:
%s`, schemaContract, raw)

	resp, err := client.Complete(ctx, llm.CompletionRequest{
		Prompt:      prompt,
		Model:       modelName,
		Temperature: 0,
		Metadata:    map[string]string{"phase": "repair"},
	})
	if err != nil {
		return nil, fmt.Errorf("repair LLM call failed: %w", err)
	}

	// Try direct parse
	candidate := strings.TrimSpace(resp.Content)
	if data, ok := ExtractJSON(candidate); ok {
		return data, nil
	}

	return nil, fmt.Errorf("repair failed: could not extract valid JSON from response")
}
