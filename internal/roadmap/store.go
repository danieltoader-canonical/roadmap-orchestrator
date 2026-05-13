package roadmap

import (
"encoding/json"
"fmt"
"os"
"path/filepath"
"strings"
)

const (
ItemsDir  = "data/roadmap_items"
IndexDir  = "data/indexes"
ReportsDir = "data/reports"
)

// LoadItem reads a single StoredItem from a JSON file.
func LoadItem(path string) (*StoredItem, error) {
data, err := os.ReadFile(path)
if err != nil {
return nil, err
}
var item StoredItem
if err := json.Unmarshal(data, &item); err != nil {
return nil, fmt.Errorf("parse %s: %w", path, err)
}
return &item, nil
}

// SaveItem writes a StoredItem as JSON + companion markdown to data/roadmap_items/<team>/.
func SaveItem(item *StoredItem, baseDir string) error {
if item.Team == "" {
return fmt.Errorf("item.Team must not be empty")
}
dir := filepath.Join(baseDir, item.Team)
if err := os.MkdirAll(dir, 0o755); err != nil {
return err
}

name := sanitizeFilename(item.ID)
jsonPath := filepath.Join(dir, name+".json")
mdPath := filepath.Join(dir, name+".md")

data, err := json.MarshalIndent(item, "", "  ")
if err != nil {
return err
}
if err := writeAtomic(jsonPath, data); err != nil {
return err
}
return writeAtomic(mdPath, []byte(RenderItemMarkdown(item)))
}

// LoadAll walks baseDir and loads every *.json file as a StoredItem.
// Returns a map of file path → item.
func LoadAll(baseDir string) (map[string]*StoredItem, error) {
items := map[string]*StoredItem{}
err := filepath.WalkDir(baseDir, func(path string, d os.DirEntry, err error) error {
if err != nil || d.IsDir() || !strings.HasSuffix(path, ".json") {
return err
}
item, err := LoadItem(path)
if err != nil {
fmt.Fprintf(os.Stderr, "warn: skipping %s: %v\n", path, err)
return nil
}
items[path] = item
return nil
})
return items, err
}

// RenderItemMarkdown produces a human-readable markdown for a StoredItem.
func RenderItemMarkdown(item *StoredItem) string {
var sb strings.Builder
w := func(s string) { sb.WriteString(s + "\n") }
wl := func(label string, items []string) {
w("## " + label)
if len(items) == 0 {
w("*(none)*")
} else {
for _, v := range items {
w("- " + v)
}
}
w("")
}

w("# " + item.Title)
w("")
w(fmt.Sprintf("> **ID:** %s  |  **Team:** %s  |  **Priority:** %s  |  **Status:** %s  |  **Cycle:** %s",
item.ID, item.Team, item.Priority, item.Status, item.Cycle))
w("")
w(item.Summary)
w("")
w("## Problem Statement")
w(item.ProblemStatement)
w("")
w("## Desired Outcome")
w(item.DesiredOutcome)
w("")
wl("Labels", item.Labels)
wl("Dependencies", item.Dependencies)
wl("Related Items", item.RelatedItems)
wl("Risks", item.Risks)
wl("Success Metrics", item.SuccessMetrics)

if len(item.SourceFiles) > 0 {
w("---")
w(fmt.Sprintf("*Source files: %s*", strings.Join(item.SourceFiles, ", ")))
}
return sb.String()
}

func sanitizeFilename(s string) string {
s = strings.ToLower(s)
var out strings.Builder
for _, r := range s {
if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
out.WriteRune(r)
} else {
out.WriteRune('-')
}
}
return strings.Trim(out.String(), "-")
}

func writeAtomic(path string, data []byte) error {
if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
return err
}
tmp := path + ".tmp"
if err := os.WriteFile(tmp, data, 0o644); err != nil {
return err
}
return os.Rename(tmp, path)
}

// loadFull loads a StoredItem from the given file path, returning nil on error.
// Used internally by validate.go to access fields not stored in the index.
func loadFull(path string) *StoredItem {
if path == "" {
return nil
}
item, err := LoadItem(path)
if err != nil {
return nil
}
return item
}
