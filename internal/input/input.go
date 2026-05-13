package input

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

var supportedExtensions = map[string]bool{
	".md":   true,
	".txt":  true,
	".yaml": true,
	".yml":  true,
	".json": true,
}

// WarnFunc is a function used to emit warnings during loading.
type WarnFunc func(msg string)

// LoadFile reads a single file as plain text.
func LoadFile(path string) (string, error) {
	return LoadFileWithWarn(path, nil)
}

// LoadFileWithWarn reads a single file with optional warning callback.
func LoadFileWithWarn(path string, warn WarnFunc) (string, error) {
	ext := strings.ToLower(filepath.Ext(path))
	if !supportedExtensions[ext] {
		return "", fmt.Errorf("unsupported file extension %q (supported: .md, .txt, .yaml, .yml, .json)", ext)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("read file %s: %w", path, err)
	}

	content := string(data)
	if len(strings.TrimSpace(content)) == 0 {
		return "", fmt.Errorf("empty input")
	}

	if len(content) < 20 && warn != nil {
		warn(fmt.Sprintf("file %s is very short (%d chars), results may be limited", path, len(content)))
	}

	return content, nil
}

// LoadFolder recursively scans a directory, sorts files by relative path, and joins them.
func LoadFolder(path string) (string, error) {
	return LoadFolderWithWarn(path, nil)
}

// LoadFolderWithWarn is like LoadFolder but accepts a warning callback.
func LoadFolderWithWarn(path string, warn WarnFunc) (string, error) {
	var files []string

	err := filepath.WalkDir(path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(p))
		if supportedExtensions[ext] {
			files = append(files, p)
		} else if warn != nil {
			rel, _ := filepath.Rel(path, p)
			warn(fmt.Sprintf("skipping unsupported file: %s", rel))
		}
		return nil
	})
	if err != nil {
		return "", fmt.Errorf("walk folder %s: %w", path, err)
	}

	if len(files) == 0 {
		return "", fmt.Errorf("empty input: no supported files found in %s", path)
	}

	sort.Strings(files)

	var parts []string
	for _, f := range files {
		rel, _ := filepath.Rel(path, f)
		data, err := os.ReadFile(f)
		if err != nil {
			return "", fmt.Errorf("read file %s: %w", f, err)
		}
		content := string(data)
		if len(content) < 20 && warn != nil {
			warn(fmt.Sprintf("file %s is very short (%d chars), results may be limited", rel, len(content)))
		}
		parts = append(parts, fmt.Sprintf("--- FILE: %s ---\n%s", rel, content))
	}

	result := strings.Join(parts, "\n")
	if len(strings.TrimSpace(result)) == 0 {
		return "", fmt.Errorf("empty input")
	}
	return result, nil
}

// LoadText validates and returns inline text.
func LoadText(text string) (string, error) {
	if len(strings.TrimSpace(text)) == 0 {
		return "", fmt.Errorf("empty input")
	}
	return text, nil
}

// LoadInteractive reads from stdin until EOF or ---END--- sentinel.
func LoadInteractive() (string, error) {
	fmt.Fprintln(os.Stderr, "Paste your roadmap text below. End with ---END--- on its own line or EOF (Ctrl+D):")

	var lines []string
	scanner := bufio.NewScanner(os.Stdin)
	for scanner.Scan() {
		line := scanner.Text()
		if line == "---END---" {
			break
		}
		lines = append(lines, line)
	}
	if err := scanner.Err(); err != nil {
		return "", fmt.Errorf("read stdin: %w", err)
	}

	result := strings.Join(lines, "\n")
	if len(strings.TrimSpace(result)) == 0 {
		return "", fmt.Errorf("empty input")
	}
	return result, nil
}
