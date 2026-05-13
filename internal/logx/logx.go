package logx

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// Level controls log verbosity.
type Level int

const (
	LevelQuiet   Level = iota
	LevelDefault       // INFO, WARN, ERROR
	LevelVerbose       // + verbose INFO
	LevelDebug         // + DEBUG
)

// Logger writes human-readable lines to a log file and JSON lines to a jsonl file.
type Logger struct {
	level     Level
	logFile   io.WriteCloser
	jsonlFile io.WriteCloser
	mu        sync.Mutex
}

type jsonlEntry struct {
	Time    string `json:"time"`
	Level   string `json:"level"`
	Message string `json:"msg"`
	Args    any    `json:"args,omitempty"`
}

// New creates a Logger. If logPath/jsonlPath are empty, only stderr is used.
func New(level Level, logPath, jsonlPath string) (*Logger, error) {
	l := &Logger{level: level}

	if logPath != "" {
		f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, fmt.Errorf("open log file %s: %w", logPath, err)
		}
		l.logFile = f
	}

	if jsonlPath != "" {
		f, err := os.OpenFile(jsonlPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			if l.logFile != nil {
				_ = l.logFile.Close()
			}
			return nil, fmt.Errorf("open jsonl file %s: %w", jsonlPath, err)
		}
		l.jsonlFile = f
	}

	return l, nil
}

func (l *Logger) Info(msg string, args ...any) {
	if l.level >= LevelDefault {
		l.log("INFO", msg, args...)
	}
}

func (l *Logger) Warn(msg string, args ...any) {
	if l.level >= LevelDefault {
		l.log("WARN", msg, args...)
	}
}

func (l *Logger) Error(msg string, args ...any) {
	l.log("ERROR", msg, args...)
}

func (l *Logger) Debug(msg string, args ...any) {
	if l.level >= LevelDebug {
		l.log("DEBUG", msg, args...)
	}
}

func (l *Logger) Verbose(msg string, args ...any) {
	if l.level >= LevelVerbose {
		l.log("INFO", msg, args...)
	}
}

func (l *Logger) log(level, msg string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now().UTC().Format(time.RFC3339)
	line := fmt.Sprintf("%s [%s] %s", now, level, msg)
	if len(args) > 0 {
		line += fmt.Sprintf(" %v", args)
	}

	// Write to stderr unless quiet
	if l.level > LevelQuiet || level == "ERROR" {
		fmt.Fprintln(os.Stderr, line)
	}

	// Write to log file
	if l.logFile != nil {
		fmt.Fprintln(l.logFile, line)
	}

	// Write to jsonl file
	if l.jsonlFile != nil {
		entry := jsonlEntry{
			Time:    now,
			Level:   level,
			Message: msg,
		}
		if len(args) > 0 {
			entry.Args = args
		}
		data, _ := json.Marshal(entry)
		fmt.Fprintln(l.jsonlFile, string(data))
	}
}

// Close flushes and closes log files.
func (l *Logger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()

	var errs []error
	if l.logFile != nil {
		if err := l.logFile.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if l.jsonlFile != nil {
		if err := l.jsonlFile.Close(); err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) > 0 {
		return errs[0]
	}
	return nil
}
