package model

import (
	"encoding/json"
	"fmt"
)

// FlexibleStringSlice deserializes either []string or []object (uses first string field value).
// This handles LLMs that return structured objects instead of plain strings for array fields.
type FlexibleStringSlice []string

func (f *FlexibleStringSlice) UnmarshalJSON(data []byte) error {
	// Try plain []string first
	var ss []string
	if err := json.Unmarshal(data, &ss); err == nil {
		*f = ss
		return nil
	}
	// Try []any — each element can be a string or an object
	var raw []json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return fmt.Errorf("FlexibleStringSlice: %w", err)
	}
	result := make([]string, 0, len(raw))
	for _, r := range raw {
		var s string
		if err := json.Unmarshal(r, &s); err == nil {
			result = append(result, s)
			continue
		}
		// It's an object — grab the first string value
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(r, &obj); err == nil {
			for _, v := range obj {
				var sv string
				if err2 := json.Unmarshal(v, &sv); err2 == nil {
					result = append(result, sv)
					break
				}
			}
		}
	}
	*f = result
	return nil
}

// RoadmapItem is the final structured output of the pipeline.
type RoadmapItem struct {
	Title                  string               `json:"title"`
	Summary                string               `json:"summary"`
	ProblemStatement       string               `json:"problem_statement"`
	DesiredOutcome         string               `json:"desired_outcome"`
	BusinessValue          string               `json:"business_value"`
	CustomerImpact         string               `json:"customer_impact"`
	TechnicalScope         FlexibleStringSlice  `json:"technical_scope"`
	NonGoals               FlexibleStringSlice  `json:"non_goals"`
	ImpactedComponents     FlexibleStringSlice  `json:"impacted_components"`
	Dependencies           FlexibleStringSlice  `json:"dependencies"`
	Risks                  FlexibleStringSlice  `json:"risks"`
	SuccessMetrics         FlexibleStringSlice  `json:"success_metrics"`
	Milestones             FlexibleStringSlice  `json:"milestones"`
	QAStrategy             FlexibleStringSlice  `json:"qa_strategy"`
	OpenQuestions          FlexibleStringSlice  `json:"open_questions"`
	SuggestedPriority      string               `json:"suggested_priority"`
	SuggestedCycleFit      string               `json:"suggested_cycle_fit"`
	EstimatedComplexity    string               `json:"estimated_complexity"`
	ConfidenceScore        float64              `json:"confidence_score"`
	ConfidenceRationale    string               `json:"confidence_rationale"`
	Assumptions            FlexibleStringSlice  `json:"assumptions"`
	Labels                 FlexibleStringSlice  `json:"labels"`
	Teams                  FlexibleStringSlice  `json:"teams"`
	ImportantDisagreements FlexibleStringSlice  `json:"important_disagreements"`
	SourceLimitations      FlexibleStringSlice  `json:"source_limitations"`
}

// RunMetadata captures all metadata about a pipeline run.
type RunMetadata struct {
	RunID                 string            `json:"run_id"`
	Timestamp             string            `json:"timestamp"`
	DurationMs            int64             `json:"duration_ms"`
	Status                string            `json:"status"`
	Binary                string            `json:"binary"`
	Version               string            `json:"version"`
	GoVersion             string            `json:"go_version"`
	CrewAIEnabled         bool              `json:"crewai_enabled"`
	InputSources          []string          `json:"input_sources"`
	InputHash             string            `json:"input_hash"`
	NormalizedInputHash   string            `json:"normalized_input_hash"`
	AgentsUsed            []string          `json:"agents_used"`
	ModelsUsed            []string          `json:"models_used"`
	ReviewMode            string            `json:"review_mode"`
	MaxCritiquesPerReview int               `json:"max_critiques_per_review"`
	Deterministic         bool              `json:"deterministic"`
	ExtendedOutput        bool              `json:"extended_output"`
	TokenUsage            TokenUsageSummary `json:"token_usage"`
	Cost                  CostSummary       `json:"cost"`
	Timing                TimingSummary     `json:"timing"`
	RedactionReport       RedactionReport   `json:"redaction_report"`
	Config                RunConfig         `json:"config"`
	Error                 string            `json:"error,omitempty"`
}

// TokenUsageSummary summarizes token usage across the run.
type TokenUsageSummary struct {
	EstimatedTotal int            `json:"estimated_total"`
	ActualTotal    int            `json:"actual_total"`
	ByPhase        map[string]int `json:"by_phase"`
}

// CostSummary captures cost information.
type CostSummary struct {
	EstimatedUSD *float64 `json:"estimated_usd"`
	ActualUSD    *float64 `json:"actual_usd"`
	PricingKnown bool     `json:"pricing_known"`
}

// TimingSummary captures per-phase timing.
type TimingSummary struct {
	ByPhaseMs map[string]int64 `json:"by_phase_ms"`
}

// RunConfig stores configuration used for the run.
type RunConfig struct {
	MarkdownTemplate string `json:"markdown_template"`
	RetryStrategy    string `json:"retry_strategy"`
}

// RedactionReport describes what was redacted from input.
type RedactionReport struct {
	SecretsDetected int      `json:"secrets_detected"`
	Categories      []string `json:"categories"`
}

// AgentContextPackage is the processed input package passed to agents.
type AgentContextPackage struct {
	OriginalText        string
	NormalizedText      string
	SummarizedText      string
	InputSources        []string
	InputHash           string
	NormalizedInputHash string
	WasSummarized       bool
	RedactionReport     RedactionReport
}

// AgentDraft is the raw output from a single agent in the draft phase.
type AgentDraft struct {
	AgentName  string
	Role       string
	Model      string
	PromptHash string
	Content    string
	Summary    string
	TokenUsage TokenUsage
	DurationMs int64
	IsMock     bool
}

// AgentReview is a peer review of one agent's draft by another.
type AgentReview struct {
	Reviewer      string
	ReviewedAgent string
	ReviewMode    string
	Content       string
	Critiques     []string
	TokenUsage    TokenUsage
	DurationMs    int64
	IsMock        bool
}

// ReviewSummary is the aggregated review for a single agent's draft.
type ReviewSummary struct {
	TargetAgent   string
	TopCritiques  []string
	Disagreements []string
	Content       string
}

// AgentRevision is the revised draft after incorporating peer reviews.
type AgentRevision struct {
	AgentName    string
	OriginalHash string
	Content      string
	TokenUsage   TokenUsage
	DurationMs   int64
	IsMock       bool
}

// SynthesizerInput is all data fed to the synthesizer agent.
type SynthesizerInput struct {
	Context         AgentContextPackage
	Revisions       []AgentRevision
	ReviewSummaries []ReviewSummary
	Disagreements   []string
	SchemaContract  string
	ExtendedOutput  bool
}

// TokenUsage tracks token counts for a single LLM call.
type TokenUsage struct {
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
}

// CrewAIInputPayload is the JSON payload sent to agent_runner.py.
type CrewAIInputPayload struct {
	RunID     string       `json:"run_id"`
	InputText string       `json:"input_text"`
	Agents    []string     `json:"agents"`
	SkillsDir string       `json:"skills_dir"`
	Config    CrewAIConfig `json:"config"`
}

// CrewAIConfig is configuration for the CrewAI subprocess.
type CrewAIConfig struct {
	Model                 string `json:"model"`
	BaseURL               string `json:"base_url"`
	ReviewMode            string `json:"review_mode"`
	MaxCritiquesPerReview int    `json:"max_critiques_per_review"`
	MaxReviews            int    `json:"max_reviews"`
	SkipReviews           bool   `json:"skip_reviews"`
	Deterministic         bool   `json:"deterministic"`
	Verbose               bool   `json:"verbose"`
}

// CrewAIOutputPayload is the JSON result from agent_runner.py.
type CrewAIOutputPayload struct {
	RunID      string            `json:"run_id"`
	Status     string            `json:"status"`
	Error      string            `json:"error,omitempty"`
	Drafts     map[string]string `json:"drafts"`
	Reviews    map[string]string `json:"reviews"`
	Revisions  map[string]string `json:"revisions"`
	TokenUsage CrewAITokenUsage  `json:"token_usage"`
}

// CrewAITokenUsage tracks token usage from the Python subprocess.
type CrewAITokenUsage struct {
	Total   int            `json:"total"`
	ByPhase map[string]int `json:"by_phase"`
}

// SynthOutputPayload is the saved synthesizer output for resume-from-synth.
type SynthOutputPayload struct {
	RunID       string      `json:"run_id"`
	Status      string      `json:"status"`
	RoadmapItem RoadmapItem `json:"roadmap_item"`
}

// QAAnswer is one agent's answer to one open question.
type QAAnswer struct {
	Agent    string `json:"agent"`
	Question string `json:"question"`
	Answer   string `json:"answer"`
}

// QAOutputPayload is the saved QA meeting output for resume-from-qa.
type QAOutputPayload struct {
	RunID     string     `json:"run_id"`
	Status    string     `json:"status"`
	Questions []string   `json:"questions"`
	Answers   []QAAnswer `json:"answers"`
}

// Skill represents a loaded agent skill file.
type Skill struct {
	Name    string
	Content string
	Path    string
}
