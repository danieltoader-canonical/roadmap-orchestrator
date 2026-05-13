package cli

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/app"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/config"
)

const version = "0.1.0"

var rootCmd = &cobra.Command{
	Use:   "roadmapai",
	Short: "AI-assisted multi-agent roadmap refinement tool",
	Long: `roadmapai refines rough roadmap ideas into structured epics
using a multi-agent AI pipeline (CrewAI + Go native fallback).`,
	SilenceUsage:  true,
	SilenceErrors: true,
}

// Execute runs the root command.
func Execute() {
	if err := rootCmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.AddCommand(newRefineCmd())
	rootCmd.AddCommand(newVersionCmd())
}

func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print the roadmapai version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("roadmapai version %s\n", version)
		},
	}
}

func newRefineCmd() *cobra.Command {
	cfg := config.Load()

	var (
		agentsFlag   string
		timeoutFlag  string
		agentTimeout string
	)

	cmd := &cobra.Command{
		Use:   "refine",
		Short: "Refine a roadmap item using the multi-agent pipeline",
		RunE: func(cmd *cobra.Command, args []string) error {
			// Parse agents flag
			if agentsFlag != "" {
				parts := strings.Split(agentsFlag, ",")
				for _, p := range parts {
					p = strings.TrimSpace(p)
					if p != "" {
						cfg.AgentFilter = append(cfg.AgentFilter, p)
					}
				}
			}

			// Parse timeouts
			if timeoutFlag != "" {
				d, err := time.ParseDuration(timeoutFlag)
				if err != nil {
					return fmt.Errorf("invalid --timeout: %w", err)
				}
				cfg.Timeout = d
			}
			if agentTimeout != "" {
				d, err := time.ParseDuration(agentTimeout)
				if err != nil {
					return fmt.Errorf("invalid --agent-timeout: %w", err)
				}
				cfg.AgentTimeout = d
			}

			// Validate mutex flags
			if cfg.InputPath != "" && cfg.InputText != "" {
				return fmt.Errorf("--input and --text are mutually exclusive")
			}

			a, err := app.New(cfg)
			if err != nil {
				fmt.Fprintf(os.Stderr, "init error: %v\n", err)
				os.Exit(10)
			}
			defer a.Close()

			ctx, cancel := context.WithTimeout(context.Background(), cfg.Timeout)
			defer cancel()

			code := a.Run(ctx)
			if code != 0 {
				os.Exit(code)
			}
			return nil
		},
	}

	// Input flags
	cmd.Flags().StringVar(&cfg.InputPath, "input", "", "Task ID (e.g. CSS-00000) or path to input file/folder. Task ID resolves to data/input/<task-id>/")
	cmd.Flags().StringVar(&cfg.InputText, "text", "", "Inline text input (mutually exclusive with --input)")
	cmd.Flags().StringVar(&cfg.OutputDir, "out", cfg.OutputDir, "Runs base directory (run dirs go to <out>/<task-id>/run-<ts>/)")
	cmd.Flags().StringVar(&cfg.ArtifactsDir, "artifacts-dir", cfg.ArtifactsDir, "Final output base directory (final files go to <artifacts-dir>/<task-id>/)")

	// Agent selection
	cmd.Flags().StringVar(&agentsFlag, "agents", "", "Comma-separated list of agents (default: all)")
	cmd.Flags().BoolVar(&cfg.NoCrewAI, "no-crewai", false, "Use native Go pipeline instead of CrewAI")
	cmd.Flags().StringVar(&cfg.FromRun, "from-run", "", "Path to a complete run dir; re-renders artifacts with zero LLM calls")
	cmd.Flags().StringVar(&cfg.FromCrewAIRun, "from-crewai-run", "", "Path to a run dir (or crewai_output.json); skips pipeline, runs synthesis+QA+post-QA")
	cmd.Flags().StringVar(&cfg.FromSynthRun, "from-synth-run", "", "Path to a run dir (or synth_output.json); skips pipeline+synthesis, runs QA meeting+post-QA")
	cmd.Flags().StringVar(&cfg.FromQARun, "from-qa-run", "", "Path to a run dir (or qa_output.json); runs post-QA synthesis and writes final artifacts")

	// Run behavior
	cmd.Flags().BoolVar(&cfg.DryRun, "dry-run", false, "Show plan and cost estimate without running")
	cmd.Flags().BoolVar(&cfg.Verbose, "verbose", false, "Print more progress detail")
	cmd.Flags().BoolVar(&cfg.Quiet, "quiet", false, "Suppress non-essential output")
	cmd.Flags().BoolVar(&cfg.Debug, "debug", false, "Print state transitions and detailed timing")

	// Pipeline config
	cmd.Flags().StringVar(&cfg.ReviewMode, "review-mode", cfg.ReviewMode, "Review mode: summary or full")
	cmd.Flags().IntVar(&cfg.MaxCritiquesPerReview, "max-critiques-per-review", cfg.MaxCritiquesPerReview, "Max critiques per reviewer per agent")
	cmd.Flags().IntVar(&cfg.MaxReviews, "max-reviews", 0, "Max cross-review calls (0=all, e.g. 5 for a fast run)")
	cmd.Flags().BoolVar(&cfg.SkipReviews, "skip-reviews", false, "Skip cross-review phase entirely (fastest run)")
	cmd.Flags().BoolVar(&cfg.Deterministic, "deterministic", cfg.Deterministic, "Preserve deterministic ordering")
	cmd.Flags().StringVar(&timeoutFlag, "timeout", "30m", "Overall run timeout")
	cmd.Flags().StringVar(&agentTimeout, "agent-timeout", "10m", "Per-agent LLM call timeout")
	cmd.Flags().StringVar(&cfg.MarkdownTemplate, "markdown-template", cfg.MarkdownTemplate, "Markdown template style (jira)")
	cmd.Flags().BoolVar(&cfg.ExtendedOutput, "extended-output", false, "Generate extended artifacts")

	// Budget
	cmd.Flags().Float64Var(&cfg.MaxCostUSD, "max-cost-usd", 0, "Abort if estimated cost exceeds this (USD)")
	cmd.Flags().IntVar(&cfg.MaxTotalTokens, "max-total-tokens", 0, "Abort if estimated tokens exceed this")

	// Output
	cmd.Flags().BoolVar(&cfg.Overwrite, "overwrite", false, "Allow overwriting existing run directory")
	cmd.Flags().BoolVar(&cfg.Yes, "yes", false, "Auto-confirm interactive prompts")

	// Model overrides
	cmd.Flags().StringVar(&cfg.Model, "model", "", "Override model for all agents")
	cmd.Flags().StringVar(&cfg.ReviewModel, "review-model", "", "Optional model for review phases")
	cmd.Flags().StringVar(&cfg.SynthesizerModel, "synthesizer-model", "", "Optional model for synthesis")
	cmd.Flags().StringVar(&cfg.FallbackModel, "fallback-model", "", "Fallback model on retry")
	cmd.Flags().StringVar(&cfg.RetryStrategy, "retry-strategy", cfg.RetryStrategy, "Retry strategy: same-model, fallback-model, none")

	return cmd
}
