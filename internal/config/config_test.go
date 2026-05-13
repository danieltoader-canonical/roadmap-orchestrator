package config_test

import (
	"os"
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/config"
)

func TestLoad_Defaults(t *testing.T) {
	// Clear relevant env vars
	os.Unsetenv("OPENAI_API_KEY")
	os.Unsetenv("OPENAI_MODEL")
	os.Unsetenv("OPENAI_BASE_URL")

	cfg := config.Load()

	if cfg.OpenAIModel != "gpt-4o-mini" {
		t.Errorf("expected default model gpt-4o-mini, got %s", cfg.OpenAIModel)
	}
	if cfg.OpenAIBaseURL != "https://api.openai.com/v1" {
		t.Errorf("unexpected base URL: %s", cfg.OpenAIBaseURL)
	}
	if cfg.ReviewMode != "summary" {
		t.Errorf("expected default review mode summary, got %s", cfg.ReviewMode)
	}
	if cfg.MaxCritiquesPerReview != 5 {
		t.Errorf("expected 5 max critiques, got %d", cfg.MaxCritiquesPerReview)
	}
	if cfg.RetryStrategy != "same-model" {
		t.Errorf("expected retry strategy same-model, got %s", cfg.RetryStrategy)
	}
}

func TestLoad_FromEnv(t *testing.T) {
	os.Setenv("OPENAI_API_KEY", "sk-test123")
	os.Setenv("OPENAI_MODEL", "gpt-4o")
	defer func() {
		os.Unsetenv("OPENAI_API_KEY")
		os.Unsetenv("OPENAI_MODEL")
	}()

	cfg := config.Load()
	if cfg.OpenAIAPIKey != "sk-test123" {
		t.Errorf("expected api key from env")
	}
	if cfg.OpenAIModel != "gpt-4o" {
		t.Errorf("expected model gpt-4o from env")
	}
}

func TestIsMockMode(t *testing.T) {
	cfg := &config.Config{}
	if !cfg.IsMockMode() {
		t.Error("expected mock mode with empty API key")
	}
	cfg.OpenAIAPIKey = "sk-test"
	if cfg.IsMockMode() {
		t.Error("expected non-mock mode with API key set")
	}
}

func TestResolveModels(t *testing.T) {
	cfg := &config.Config{
		OpenAIModel: "gpt-4o-mini",
	}
	cfg.ResolveModels()
	if cfg.ResolvedModel != "gpt-4o-mini" {
		t.Errorf("expected resolved model gpt-4o-mini, got %s", cfg.ResolvedModel)
	}
	if cfg.ResolvedReviewModel != "gpt-4o-mini" {
		t.Errorf("expected review model to fall back to base")
	}

	// Override with flag
	cfg.Model = "gpt-4o"
	cfg.ReviewModel = "gpt-3.5-turbo"
	cfg.ResolveModels()
	if cfg.ResolvedModel != "gpt-4o" {
		t.Errorf("expected flag override model gpt-4o")
	}
	if cfg.ResolvedReviewModel != "gpt-3.5-turbo" {
		t.Errorf("expected review model gpt-3.5-turbo")
	}
}
