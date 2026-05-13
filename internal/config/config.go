package config

import (
	"os"
	"strconv"
	"time"

	"github.com/joho/godotenv"
)

// Config holds all runtime configuration for a roadmapai run.
type Config struct {
	// LLM
	OpenAIAPIKey           string
	OpenAIBaseURL          string
	OpenAIModel            string
	OpenAIReviewModel      string
	OpenAISynthesizerModel string
	OpenAIFallbackModel    string

	// Run behavior
	InputPath             string
	InputDir              string // resolved absolute path to the task input folder
	TaskID                string // derived from --input (e.g. "CSS-00000")
	InputText             string
	OutputDir             string // run directories base: ./data/runs/<taskID>/run-<ts>/
	ArtifactsDir          string // final output base: ./data/output/<taskID>/
	AgentFilter           []string
	NoCrewAI              bool
	FromRun          string // path to a complete run dir — re-renders artifacts with zero LLM calls
	FromCrewAIRun    string // path to a run dir or crewai_output.json — skips pipeline, runs synth+QA
	FromSynthRun     string // path to a run dir or synth_output.json — skips pipeline+synth, runs QA
	FromQARun        string // path to a run dir or qa_output.json — skips everything, writes artifacts
	DryRun                bool
	Verbose               bool
	Quiet                 bool
	Debug                 bool
	ReviewMode            string
	MaxCritiquesPerReview int
	MaxReviews            int // 0 = all pairs; N = run at most N review calls
	SkipReviews           bool
	Deterministic         bool
	Timeout               time.Duration
	AgentTimeout          time.Duration
	MarkdownTemplate      string
	ExtendedOutput        bool
	MaxCostUSD            float64
	MaxTotalTokens        int
	Overwrite             bool
	Yes                   bool
	Model                 string
	ReviewModel           string
	SynthesizerModel      string
	FallbackModel         string
	RetryStrategy         string

	// Resolved models (after applying precedence)
	ResolvedModel         string
	ResolvedReviewModel   string
	ResolvedSynthModel    string
	ResolvedFallbackModel string
}

// Load reads config from environment variables and .env file.
func Load() *Config {
	_ = godotenv.Load()

	cfg := &Config{
		OpenAIAPIKey:           getenv("OPENAI_API_KEY", ""),
		OpenAIBaseURL:          getenv("OPENAI_BASE_URL", "https://api.openai.com/v1"),
		OpenAIModel:            getenv("OPENAI_MODEL", "gpt-4o-mini"),
		OpenAIReviewModel:      getenv("OPENAI_REVIEW_MODEL", ""),
		OpenAISynthesizerModel: getenv("OPENAI_SYNTHESIZER_MODEL", ""),
		OpenAIFallbackModel:    getenv("OPENAI_FALLBACK_MODEL", ""),
		OutputDir:              "./data/runs",
		ArtifactsDir:           "./data/output",
		ReviewMode:             "summary",
		MaxCritiquesPerReview:  getenvInt("MAX_CRITIQUES_PER_REVIEW", 5),
		MaxReviews:             getenvInt("MAX_REVIEWS", 0),
		Deterministic:          true,
		Timeout:                30 * time.Minute,
		AgentTimeout:           10 * time.Minute,
		MarkdownTemplate:       "jira",
		RetryStrategy:          "same-model",
	}
	return cfg
}

// ResolveModels applies flag/env precedence to determine final model names.
func (c *Config) ResolveModels() {
	base := c.OpenAIModel
	if c.Model != "" {
		base = c.Model
	}
	c.ResolvedModel = base

	if c.ReviewModel != "" {
		c.ResolvedReviewModel = c.ReviewModel
	} else if c.OpenAIReviewModel != "" {
		c.ResolvedReviewModel = c.OpenAIReviewModel
	} else {
		c.ResolvedReviewModel = base
	}

	if c.SynthesizerModel != "" {
		c.ResolvedSynthModel = c.SynthesizerModel
	} else if c.OpenAISynthesizerModel != "" {
		c.ResolvedSynthModel = c.OpenAISynthesizerModel
	} else {
		c.ResolvedSynthModel = base
	}

	if c.FallbackModel != "" {
		c.ResolvedFallbackModel = c.FallbackModel
	} else {
		c.ResolvedFallbackModel = c.OpenAIFallbackModel
	}
}

// IsMockMode returns true when no API key is configured.
func (c *Config) IsMockMode() bool {
	return c.OpenAIAPIKey == ""
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func getenvInt(key string, def int) int {
	if v := os.Getenv(key); v != "" {
		if i, err := strconv.Atoi(v); err == nil {
			return i
		}
	}
	return def
}
