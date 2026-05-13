package agents

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/config"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/llm"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/review"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/skills"
)

// PipelineResult is the output of the native Go agent pipeline.
type PipelineResult struct {
	Drafts     map[string]string
	Reviews    map[string]string
	Revisions  map[string]string
	TokenUsage model.CrewAITokenUsage
}

// RunPipeline executes the full multi-phase agent pipeline natively in Go.
func RunPipeline(
	ctx context.Context,
	cfg *config.Config,
	input model.AgentContextPackage,
	skillList []model.Skill,
	client llm.LLMClient,
) (PipelineResult, error) {
	agentNames := cfg.AgentFilter
	if len(agentNames) == 0 {
		// All agents except synthesizer
		for _, name := range skills.FixedAgentNames {
			if name != "synthesizer" {
				agentNames = append(agentNames, name)
			}
		}
	}

	tokenUsage := model.CrewAITokenUsage{ByPhase: map[string]int{}}
	var mu sync.Mutex

	addTokens := func(phase string, tokens int) {
		mu.Lock()
		defer mu.Unlock()
		tokenUsage.ByPhase[phase] += tokens
		tokenUsage.Total += tokens
	}

	// Phase 1: Draft generation (parallel)
	drafts, err := runDraftPhase(ctx, cfg, input, agentNames, skillList, client, addTokens)
	if err != nil {
		return PipelineResult{}, fmt.Errorf("draft phase: %w", err)
	}

	// Phase 2: Summarize drafts if review-mode=summary
	draftInputs := drafts
	if cfg.ReviewMode == "summary" {
		draftInputs, err = runSummarizePhase(ctx, cfg, drafts, agentNames, client, addTokens)
		if err != nil {
			return PipelineResult{}, fmt.Errorf("summarize phase: %w", err)
		}
	}

	// Phase 3: Cross-reviews (parallel)
	reviewMap, agentReviews, err := runReviewPhase(ctx, cfg, draftInputs, agentNames, skillList, client, addTokens)
	if err != nil {
		return PipelineResult{}, fmt.Errorf("review phase: %w", err)
	}

	// Phase 4: Aggregate reviews (in memory, no LLM calls)
	reviewSummaries := aggregateReviews(agentReviews, agentNames, cfg.MaxCritiquesPerReview)
	_ = reviewSummaries

	// Phase 5: Revisions (parallel)
	revisions, err := runRevisionPhase(ctx, cfg, drafts, agentNames, reviewMap, skillList, client, addTokens)
	if err != nil {
		return PipelineResult{}, fmt.Errorf("revision phase: %w", err)
	}

	return PipelineResult{
		Drafts:     drafts,
		Reviews:    reviewMap,
		Revisions:  revisions,
		TokenUsage: tokenUsage,
	}, nil
}

type addTokensFunc func(phase string, tokens int)

func getSkill(skillList []model.Skill, name string) string {
	for _, s := range skillList {
		if s.Name == name {
			return s.Content
		}
	}
	return ""
}

func runDraftPhase(
	ctx context.Context,
	cfg *config.Config,
	input model.AgentContextPackage,
	agentNames []string,
	skillList []model.Skill,
	client llm.LLMClient,
	addTokens addTokensFunc,
) (map[string]string, error) {
	type result struct {
		name    string
		content string
		err     error
	}

	results := make(chan result, len(agentNames))
	var wg sync.WaitGroup

	inputText := input.NormalizedText
	if input.WasSummarized {
		inputText = input.SummarizedText
	}

	for _, name := range agentNames {
		wg.Add(1)
		go func(agentName string) {
			defer wg.Done()
			skill := getSkill(skillList, agentName)
			prompt := buildDraftPrompt(skill, inputText, agentName)

			agentCtx, cancel := context.WithTimeout(ctx, cfg.AgentTimeout)
			defer cancel()

			var content string
			var err error

			for attempt := 0; attempt < maxAttempts(cfg.RetryStrategy); attempt++ {
				modelName := cfg.ResolvedModel
				if attempt > 0 && cfg.RetryStrategy == "fallback-model" && cfg.ResolvedFallbackModel != "" {
					modelName = cfg.ResolvedFallbackModel
				}

				resp, callErr := client.Complete(agentCtx, llm.CompletionRequest{
					Prompt:   prompt,
					Model:    modelName,
					Temperature: draftTemperature(cfg.Deterministic),
					Metadata: map[string]string{"agent": agentName, "phase": "draft"},
				})
				if callErr != nil {
					if cfg.RetryStrategy == "none" {
						err = callErr
						break
					}
					err = callErr
					time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
					continue
				}
				content = resp.Content
				addTokens("draft", resp.TokenUsage.TotalTokens)
				err = nil
				break
			}

			if err != nil {
				results <- result{name: agentName, err: fmt.Errorf("agent %s draft failed: %w", agentName, err)}
				return
			}
			results <- result{name: agentName, content: content}
		}(name)
	}

	wg.Wait()
	close(results)

	drafts := map[string]string{}
	for r := range results {
		if r.err != nil {
			return nil, r.err
		}
		drafts[r.name] = r.content
	}
	return drafts, nil
}

func runSummarizePhase(
	ctx context.Context,
	cfg *config.Config,
	drafts map[string]string,
	agentNames []string,
	client llm.LLMClient,
	addTokens addTokensFunc,
) (map[string]string, error) {
	type result struct {
		name    string
		content string
		err     error
	}

	results := make(chan result, len(agentNames))
	var wg sync.WaitGroup

	for _, name := range agentNames {
		wg.Add(1)
		go func(agentName string) {
			defer wg.Done()
			draft := drafts[agentName]
			if len(draft) <= 500 {
				results <- result{name: agentName, content: draft}
				return
			}

			prompt := fmt.Sprintf("Summarize this agent draft in 200 words or fewer, preserving key risks, assumptions, and open questions:\n\n%s", draft)
			agentCtx, cancel := context.WithTimeout(ctx, cfg.AgentTimeout)
			defer cancel()

			resp, err := client.Complete(agentCtx, llm.CompletionRequest{
				Prompt:   prompt,
				Model:    cfg.ResolvedReviewModel,
				Temperature: 0,
				Metadata: map[string]string{"agent": agentName, "phase": "summarize"},
			})
			if err != nil {
				// Fall back to truncation
				results <- result{name: agentName, content: draft[:500] + "..."}
				return
			}
			addTokens("summarize", resp.TokenUsage.TotalTokens)
			results <- result{name: agentName, content: resp.Content}
		}(name)
	}

	wg.Wait()
	close(results)

	summaries := map[string]string{}
	for r := range results {
		if r.err != nil {
			return nil, r.err
		}
		summaries[r.name] = r.content
	}
	return summaries, nil
}

func runReviewPhase(
	ctx context.Context,
	cfg *config.Config,
	draftInputs map[string]string,
	agentNames []string,
	skillList []model.Skill,
	client llm.LLMClient,
	addTokens addTokensFunc,
) (map[string]string, []model.AgentReview, error) {
	type result struct {
		key     string
		content string
		review  model.AgentReview
		err     error
	}

	total := len(agentNames) * (len(agentNames) - 1)
	if total == 0 {
		return map[string]string{}, nil, nil
	}

	results := make(chan result, total)
	var wg sync.WaitGroup

	for _, reviewer := range agentNames {
		for _, reviewed := range agentNames {
			if reviewer == reviewed {
				continue
			}
			wg.Add(1)
			go func(reviewerName, reviewedName string) {
				defer wg.Done()
				key := fmt.Sprintf("%s__reviews__%s", reviewerName, reviewedName)
				reviewerSkill := getSkill(skillList, reviewerName)
				prompt := buildReviewPrompt(reviewerSkill, reviewerName, reviewedName, draftInputs[reviewedName], cfg.MaxCritiquesPerReview)

				agentCtx, cancel := context.WithTimeout(ctx, cfg.AgentTimeout)
				defer cancel()

				resp, err := client.Complete(agentCtx, llm.CompletionRequest{
					Prompt:   prompt,
					Model:    cfg.ResolvedReviewModel,
					Temperature: draftTemperature(cfg.Deterministic),
					Metadata: map[string]string{
						"agent":          reviewerName,
						"reviewed_agent": reviewedName,
						"phase":          "review",
					},
				})
				if err != nil {
					results <- result{key: key, err: fmt.Errorf("review %s->%s failed: %w", reviewerName, reviewedName, err)}
					return
				}
				addTokens("review", resp.TokenUsage.TotalTokens)

				critiques := review.ParseCritiques(resp.Content)

				agentRev := model.AgentReview{
					Reviewer:      reviewerName,
					ReviewedAgent: reviewedName,
					ReviewMode:    cfg.ReviewMode,
					Content:       resp.Content,
					Critiques:     critiques,
					IsMock:        strings.Contains(resp.Content, "[MOCK]"),
				}
				results <- result{key: key, content: resp.Content, review: agentRev}
			}(reviewer, reviewed)
		}
	}

	wg.Wait()
	close(results)

	reviewMap := map[string]string{}
	var agentReviews []model.AgentReview
	for r := range results {
		if r.err != nil {
			return nil, nil, r.err
		}
		reviewMap[r.key] = r.content
		agentReviews = append(agentReviews, r.review)
	}
	return reviewMap, agentReviews, nil
}

func aggregateReviews(agentReviews []model.AgentReview, agentNames []string, maxCritiques int) []model.ReviewSummary {
	var summaries []model.ReviewSummary
	for _, name := range agentNames {
		s := review.Aggregate(agentReviews, name, maxCritiques)
		summaries = append(summaries, s)
	}
	return summaries
}

func runRevisionPhase(
	ctx context.Context,
	cfg *config.Config,
	drafts map[string]string,
	agentNames []string,
	reviewMap map[string]string,
	skillList []model.Skill,
	client llm.LLMClient,
	addTokens addTokensFunc,
) (map[string]string, error) {
	type result struct {
		name    string
		content string
		err     error
	}

	results := make(chan result, len(agentNames))
	var wg sync.WaitGroup

	for _, name := range agentNames {
		wg.Add(1)
		go func(agentName string) {
			defer wg.Done()

			// Collect relevant reviews
			var relevantReviews []string
			for key, content := range reviewMap {
				if strings.HasSuffix(key, "__"+agentName) {
					reviewer := strings.Split(key, "__reviews__")[0]
					relevantReviews = append(relevantReviews, fmt.Sprintf("### Review from %s:\n%s", reviewer, content))
				}
			}

			skill := getSkill(skillList, agentName)
			prompt := buildRevisionPrompt(skill, agentName, drafts[agentName], strings.Join(relevantReviews, "\n\n"))

			agentCtx, cancel := context.WithTimeout(ctx, cfg.AgentTimeout)
			defer cancel()

			var content string
			var err error

			for attempt := 0; attempt < maxAttempts(cfg.RetryStrategy); attempt++ {
				modelName := cfg.ResolvedModel
				if attempt > 0 && cfg.RetryStrategy == "fallback-model" && cfg.ResolvedFallbackModel != "" {
					modelName = cfg.ResolvedFallbackModel
				}

				resp, callErr := client.Complete(agentCtx, llm.CompletionRequest{
					Prompt:   prompt,
					Model:    modelName,
					Temperature: draftTemperature(cfg.Deterministic),
					Metadata: map[string]string{"agent": agentName, "phase": "revision"},
				})
				if callErr != nil {
					if cfg.RetryStrategy == "none" {
						err = callErr
						break
					}
					err = callErr
					time.Sleep(time.Duration(attempt+1) * 500 * time.Millisecond)
					continue
				}
				content = resp.Content
				addTokens("revision", resp.TokenUsage.TotalTokens)
				err = nil
				break
			}

			if err != nil {
				results <- result{name: agentName, err: fmt.Errorf("agent %s revision failed: %w", agentName, err)}
				return
			}
			results <- result{name: agentName, content: content}
		}(name)
	}

	wg.Wait()
	close(results)

	revisions := map[string]string{}
	for r := range results {
		if r.err != nil {
			return nil, r.err
		}
		revisions[r.name] = r.content
	}
	return revisions, nil
}

func buildDraftPrompt(skillContent, inputText, agentName string) string {
	if skillContent == "" {
		return fmt.Sprintf("You are %s. Analyze the following roadmap input and produce a structured analysis:\n\n%s", agentName, inputText)
	}
	return fmt.Sprintf("%s\n\n---\n\n## Roadmap Input\n\n%s\n\n---\n\nProduce your structured analysis following your role and output format.", skillContent, inputText)
}

func buildReviewPrompt(skillContent, reviewerName, reviewedName, draftContent string, maxCritiques int) string {
	return fmt.Sprintf(
		"%s\n\n---\n\nAs %s, review this draft from %s and provide up to %d specific critiques.\n\nDraft:\n%s\n\n---\n\nList each critique on a new line starting with a number and period (e.g. '1. ...').",
		skillContent, reviewerName, reviewedName, maxCritiques, draftContent,
	)
}

func buildRevisionPrompt(skillContent, agentName, originalDraft, reviewsText string) string {
	return fmt.Sprintf(
		"%s\n\n---\n\nRevise your original draft based on peer reviews. Incorporate valid critiques.\n\n## Original Draft\n%s\n\n## Peer Reviews\n%s\n\n---\n\nProduce a revised structured analysis.",
		skillContent, originalDraft, reviewsText,
	)
}

func draftTemperature(deterministic bool) float64 {
	if deterministic {
		return 0
	}
	return 0.3
}

func maxAttempts(retryStrategy string) int {
	switch retryStrategy {
	case "none":
		return 1
	case "same-model", "fallback-model":
		return 3
	default:
		return 2
	}
}
