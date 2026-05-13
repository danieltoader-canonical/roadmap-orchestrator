package roadmap

import (
"encoding/json"
"fmt"
"os"
"path/filepath"
"strings"
"time"
)

// requiredFields returns the list of missing required field names for an item.
func requiredFields(item *StoredItem) []string {
var missing []string
if item.ID == "" { missing = append(missing, "id") }
if item.Title == "" { missing = append(missing, "title") }
if item.Team == "" { missing = append(missing, "team") }
if item.ProblemStatement == "" { missing = append(missing, "problem_statement") }
if item.DesiredOutcome == "" { missing = append(missing, "desired_outcome") }
if item.Priority == "" { missing = append(missing, "priority") }
if item.Status == "" { missing = append(missing, "status") }
if len(item.SuccessMetrics) == 0 { missing = append(missing, "success_metrics") }
return missing
}

// Rebuild scans baseDir for all roadmap item JSON files and writes the index to indexDir.
func Rebuild(baseDir, indexDir string) (*Index, error) {
items, err := LoadAll(baseDir)
if err != nil && !os.IsNotExist(err) {
return nil, fmt.Errorf("load items: %w", err)
}

idx := &Index{
GeneratedAt: time.Now().UTC().Format(time.RFC3339),
TotalItems:  len(items),
}

for path, item := range items {
entry := IndexEntry{
ID:           item.ID,
Title:        item.Title,
Team:         item.Team,
Summary:      item.Summary,
Priority:     item.Priority,
Cycle:        item.Cycle,
Status:       item.Status,
Labels:       item.Labels,
Dependencies: item.Dependencies,
RelatedItems: item.RelatedItems,
FilePath:     path,
}
idx.Items = append(idx.Items, entry)
}

if err := os.MkdirAll(indexDir, 0o755); err != nil {
return nil, err
}
data, err := json.MarshalIndent(idx, "", "  ")
if err != nil {
return nil, err
}
if err := writeAtomic(filepath.Join(indexDir, "roadmap_index.json"), data); err != nil {
return nil, err
}
return idx, nil
}

// LoadIndex reads the index from indexDir.
func LoadIndex(indexDir string) (*Index, error) {
data, err := os.ReadFile(filepath.Join(indexDir, "roadmap_index.json"))
if err != nil {
return nil, fmt.Errorf("index not found — run 'roadmapai index rebuild' first: %w", err)
}
var idx Index
if err := json.Unmarshal(data, &idx); err != nil {
return nil, err
}
return &idx, nil
}

// ListItems returns index entries filtered by team, cycle, priority, label (empty = no filter).
func ListItems(idx *Index, team, cycle, priority, label string) []IndexEntry {
var out []IndexEntry
for _, e := range idx.Items {
if team != "" && !strings.EqualFold(e.Team, team) { continue }
if cycle != "" && !strings.EqualFold(e.Cycle, cycle) { continue }
if priority != "" && !strings.EqualFold(e.Priority, priority) { continue }
if label != "" {
found := false
for _, l := range e.Labels {
if strings.EqualFold(l, label) { found = true; break }
}
if !found { continue }
}
out = append(out, e)
}
return out
}

// IndexByTeam groups index entries by team.
func IndexByTeam(idx *Index) map[string][]IndexEntry {
m := map[string][]IndexEntry{}
for _, e := range idx.Items {
m[e.Team] = append(m[e.Team], e)
}
return m
}

// MissingFields returns a map of item ID → missing field names for items with incomplete required fields.
func MissingFields(items map[string]*StoredItem) map[string][]string {
out := map[string][]string{}
for _, item := range items {
if missing := requiredFields(item); len(missing) > 0 {
id := item.ID
if id == "" { id = "(no id)" }
out[id] = missing
}
}
return out
}
