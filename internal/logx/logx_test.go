package logx_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/logx"
)

func TestLogger_StderrOnly(t *testing.T) {
	l, err := logx.New(logx.LevelDefault, "", "")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	// Should not panic
	l.Info("test info message")
	l.Warn("test warn message")
	l.Error("test error message")
	l.Debug("test debug message (should be suppressed)")
}

func TestLogger_FilesCreated(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "run.log")
	jsonlPath := filepath.Join(dir, "run.jsonl")

	l, err := logx.New(logx.LevelVerbose, logPath, jsonlPath)
	if err != nil {
		t.Fatal(err)
	}

	l.Info("hello world")
	l.Verbose("verbose message")
	l.Error("error message")

	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	// Check log file
	logData, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(logData), "hello world") {
		t.Error("log file should contain info message")
	}

	// Check jsonl file
	jsonlData, err := os.ReadFile(jsonlPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(jsonlData), `"msg"`) {
		t.Error("jsonl file should contain structured entries")
	}
}

func TestLogger_DebugSuppressed(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "run.log")

	l, err := logx.New(logx.LevelDefault, logPath, "")
	if err != nil {
		t.Fatal(err)
	}
	l.Debug("this should not appear")
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}

	data, _ := os.ReadFile(logPath)
	if strings.Contains(string(data), "this should not appear") {
		t.Error("debug message should be suppressed at LevelDefault")
	}
}
