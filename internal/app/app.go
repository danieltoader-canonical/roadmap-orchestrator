package app

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/config"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/logx"
	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/orchestrator"
)

// App wires together config, logger, and orchestrator.
type App struct {
	cfg    *config.Config
	logger *logx.Logger
}

// New creates a fully wired App from the given config.
func New(cfg *config.Config) (*App, error) {
	level := logx.LevelDefault
	if cfg.Quiet {
		level = logx.LevelQuiet
	} else if cfg.Debug {
		level = logx.LevelDebug
	} else if cfg.Verbose {
		level = logx.LevelVerbose
	}

	// We create log files in the output dir but only after the run dir is created.
	// For now, use stderr-only logger; orchestrator will handle file logging.
	logger, err := logx.New(level, "", "")
	if err != nil {
		return nil, fmt.Errorf("create logger: %w", err)
	}

	return &App{cfg: cfg, logger: logger}, nil
}

// Run executes the pipeline and handles exit codes.
func (a *App) Run(ctx context.Context) int {
	if err := os.MkdirAll(a.cfg.OutputDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "error: cannot create output dir %s: %v\n", a.cfg.OutputDir, err)
		return 6
	}

	o := orchestrator.New(a.cfg, a.logger)
	err := o.Run(ctx)
	if err != nil {
		msg := err.Error()
		switch {
		case contains(msg, "exit 1"):
			fmt.Fprintf(os.Stderr, "input error: %v\n", err)
			return 1
		case contains(msg, "exit 2"):
			fmt.Fprintf(os.Stderr, "config error: %v\n", err)
			return 2
		case contains(msg, "exit 3"):
			fmt.Fprintf(os.Stderr, "skill error: %v\n", err)
			return 3
		case contains(msg, "exit 4"):
			fmt.Fprintf(os.Stderr, "LLM/subprocess error: %v\n", err)
			return 4
		case contains(msg, "exit 5"):
			fmt.Fprintf(os.Stderr, "JSON validation error: %v\n", err)
			return 5
		case contains(msg, "exit 6"):
			fmt.Fprintf(os.Stderr, "output write error: %v\n", err)
			return 6
		case contains(msg, "exit 8"):
			fmt.Fprintf(os.Stderr, "budget exceeded: %v\n", err)
			return 8
		default:
			fmt.Fprintf(os.Stderr, "error: %v\n", err)
			return 10
		}
	}
	return 0
}

// Close releases resources.
func (a *App) Close() {
	_ = a.logger.Close()
}

// LogDir returns the path to the run log directory.
func LogDir(outputDir string) string {
	return filepath.Join(outputDir, "logs")
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(s) > 0 && containsStr(s, sub))
}

func containsStr(s, sub string) bool {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return true
		}
	}
	return false
}
