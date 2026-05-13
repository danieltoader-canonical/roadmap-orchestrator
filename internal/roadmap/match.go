package roadmap

import (
"fmt"
"os"
"path/filepath"
"strings"
)

var stopWords = map[string]bool{
"the": true, "and": true, "for": true, "that": true, "this": true,
"with": true, "from": true, "have": true, "will": true, "should": true,
"must": true, "when": true, "into": true, "each": true, "also": true,
"been": true, "more": true, "than": true,
}

// Match detects possibly related roadmap items using local heuristics and writes
// data/reports/possible_matches.md. Returns matched pairs.
func Match(items map[string]*StoredItem, reportsDir string) ([]MatchResult, error) {
itemList := make([]*StoredItem, 0, len(items))
for _, item := range items {
itemList = append(itemList, item)
}

// Build index entries for MatchResult
entryFor := func(item *StoredItem) IndexEntry {
return IndexEntry{
ID: item.ID, Title: item.Title, Team: item.Team,
Priority: item.Priority, Cycle: item.Cycle, Status: item.Status,
Labels: item.Labels, Dependencies: item.Dependencies, FilePath: "",
}
}

var results []MatchResult
seen := map[string]bool{}

for i := 0; i < len(itemList); i++ {
for j := i + 1; j < len(itemList); j++ {
a, b := itemList[i], itemList[j]
if a.ID == b.ID {
continue
}
key := a.ID + "||" + b.ID
if seen[key] {
continue
}
seen[key] = true

reasons, score := matchScore(a, b)
if len(reasons) == 0 {
continue
}
conf := "low"
if score >= 3 {
conf = "high"
} else if score == 2 {
conf = "medium"
}
results = append(results, MatchResult{
ItemA:      entryFor(a),
ItemB:      entryFor(b),
Reasons:    reasons,
Score:      score,
Confidence: conf,
})
}
}

if err := os.MkdirAll(reportsDir, 0o755); err != nil {
return nil, err
}
_ = writeAtomic(filepath.Join(reportsDir, "possible_matches.md"), []byte(renderMatchMD(results)))
return results, nil
}

func matchScore(a, b *StoredItem) ([]string, int) {
var reasons []string

shared := sharedStrings(a.Labels, b.Labels)
if len(shared) > 0 {
reasons = append(reasons, fmt.Sprintf("shared labels: %s", strings.Join(shared, ", ")))
}

sharedDeps := sharedStrings(a.Dependencies, b.Dependencies)
if len(sharedDeps) > 0 {
reasons = append(reasons, fmt.Sprintf("shared dependencies: %s", strings.Join(sharedDeps, ", ")))
}

titleWords := sharedKeywords(a.Title, b.Title, 4)
if len(titleWords) > 0 {
reasons = append(reasons, fmt.Sprintf("similar title keywords: %s", strings.Join(titleWords, ", ")))
}

bodyA := a.ProblemStatement + " " + a.DesiredOutcome + " " + a.Summary
bodyB := b.ProblemStatement + " " + b.DesiredOutcome + " " + b.Summary
bodyWords := sharedKeywords(bodyA, bodyB, 5)
if len(bodyWords) >= 3 {
n := len(bodyWords)
if n > 3 {
n = 3
}
reasons = append(reasons, fmt.Sprintf("repeated phrases: %s", strings.Join(bodyWords[:n], ", ")))
}

if containsID(a.Dependencies, b.ID) || containsID(b.Dependencies, a.ID) ||
containsID(a.RelatedItems, b.ID) || containsID(b.RelatedItems, a.ID) {
reasons = append(reasons, "direct reference between items")
}

return reasons, len(reasons)
}

func sharedStrings(a, b []string) []string {
set := map[string]bool{}
for _, v := range a {
set[strings.ToLower(v)] = true
}
var shared []string
for _, v := range b {
if set[strings.ToLower(v)] {
shared = append(shared, v)
}
}
return shared
}

func sharedKeywords(a, b string, minLen int) []string {
setA := map[string]bool{}
for _, w := range keywords(a, minLen) {
setA[w] = true
}
seen := map[string]bool{}
var shared []string
for _, w := range keywords(b, minLen) {
if setA[w] && !seen[w] {
shared = append(shared, w)
seen[w] = true
}
}
return shared
}

func keywords(text string, minLen int) []string {
words := strings.Fields(strings.ToLower(text))
var out []string
for _, w := range words {
w = strings.Trim(w, ".,;:!?\"'()")
if len(w) >= minLen && !stopWords[w] {
out = append(out, w)
}
}
return out
}

func containsID(list []string, id string) bool {
for _, v := range list {
if v == id {
return true
}
}
return false
}

func renderMatchMD(results []MatchResult) string {
var sb strings.Builder
w := func(s string) { sb.WriteString(s + "\n") }

w("# Possible Roadmap Item Matches")
w("")
if len(results) == 0 {
w("No significant matches detected.")
return sb.String()
}
w(fmt.Sprintf("**%d possible match(es) detected.**", len(results)))
w("")

for i, r := range results {
w(fmt.Sprintf("## Match %d — Confidence: %s", i+1, strings.ToUpper(r.Confidence)))
w(fmt.Sprintf("- **A:** [%s] %s (team: %s)", r.ItemA.ID, r.ItemA.Title, r.ItemA.Team))
w(fmt.Sprintf("- **B:** [%s] %s (team: %s)", r.ItemB.ID, r.ItemB.Title, r.ItemB.Team))
w("- **Reasons:**")
for _, reason := range r.Reasons {
w("  - " + reason)
}
w("")
}
return sb.String()
}
