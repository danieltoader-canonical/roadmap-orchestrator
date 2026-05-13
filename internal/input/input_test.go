package input_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/input"
)

func TestLoadText_Valid(t *testing.T) {
	text := "This is valid roadmap input text with enough content."
	result, err := input.LoadText(text)
	if err != nil {
		t.Fatal(err)
	}
	if result != text {
		t.Error("expected pass-through text")
	}
}

func TestLoadText_Empty(t *testing.T) {
	_, err := input.LoadText("   ")
	if err == nil {
		t.Error("expected error for empty input")
	}
	if !strings.Contains(err.Error(), "empty input") {
		t.Errorf("expected 'empty input' error, got: %v", err)
	}
}

func TestLoadFile_Valid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.md")
	content := "# Test\n\nThis is test content for input loading."
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	result, err := input.LoadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if result != content {
		t.Error("expected file content")
	}
}

func TestLoadFile_UnsupportedExtension(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.pdf")
	os.WriteFile(path, []byte("content"), 0o644)

	_, err := input.LoadFile(path)
	if err == nil {
		t.Error("expected error for unsupported extension")
	}
}

func TestLoadFile_Empty(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "empty.md")
	os.WriteFile(path, []byte("   "), 0o644)

	_, err := input.LoadFile(path)
	if err == nil {
		t.Error("expected error for empty file")
	}
}

func TestLoadFolder_Valid(t *testing.T) {
	dir := t.TempDir()
	f1 := filepath.Join(dir, "a.md")
	f2 := filepath.Join(dir, "b.txt")
	os.WriteFile(f1, []byte("# Feature A\n\nThis is feature A content."), 0o644)
	os.WriteFile(f2, []byte("Feature B content here with enough text."), 0o644)

	result, err := input.LoadFolder(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "--- FILE: a.md ---") {
		t.Error("expected file separator for a.md")
	}
	if !strings.Contains(result, "--- FILE: b.txt ---") {
		t.Error("expected file separator for b.txt")
	}
}

func TestLoadFolder_Empty(t *testing.T) {
	dir := t.TempDir()
	_, err := input.LoadFolder(dir)
	if err == nil {
		t.Error("expected error for empty folder")
	}
}

func TestLoadFolderWithWarn_SkipsUnsupported(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "good.md"), []byte("# Good file\n\nContent here."), 0o644)
	os.WriteFile(filepath.Join(dir, "bad.pdf"), []byte("binary"), 0o644)

	var warnings []string
	result, err := input.LoadFolderWithWarn(dir, func(msg string) {
		warnings = append(warnings, msg)
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(result, "Good file") {
		t.Error("expected good.md content")
	}
	if len(warnings) == 0 {
		t.Error("expected warning for skipped .pdf file")
	}
}
