package roadmap

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Validate checks all (optionally cycle-filtered) items against planning rules.
func Validate(idx *Index, cycle string) *ValidationReport {
idSet := map[string]bool{}
for _, e := range idx.Items {
idSet[e.ID] = true
}

report := &ValidationReport{
Cycle:       cycle,
GeneratedAt: time.Now().UTC().Format(time.RFC3339),
TotalItems:  len(idx.Items),
}

for _, e := range idx.Items {
if cycle != "" && e.Cycle != cycle {
continue
}
issues := validateEntry(e, cycle, idSet)
report.Issues = append(report.Issues, issues...)
}

report.FailCount = len(report.Issues)
report.PassCount = report.TotalItems - countDistinctItems(report.Issues)
return report
}

func validateEntry(e IndexEntry, cycle string, idSet map[string]bool) []ValidationIssue {
var issues []ValidationIssue
add := func(field, msg string) {
issues = append(issues, ValidationIssue{
ItemID:  e.ID,
Title:   e.Title,
Team:    e.Team,
Field:   field,
Message: msg,
})
}

if strings.TrimSpace(e.Title) == "" {
add("title", "title is required")
}
if strings.TrimSpace(e.Team) == "" {
add("team", "team is required")
}
if strings.TrimSpace(e.Status) == "" {
add("status", "status is required")
}
if strings.TrimSpace(e.Priority) == "" {
add("priority", "priority is required")
}

full := loadFull(e.FilePath)
if full != nil {
if strings.TrimSpace(full.ProblemStatement) == "" {
add("problem_statement", "problem statement is required")
}
if strings.TrimSpace(full.DesiredOutcome) == "" {
add("desired_outcome", "desired outcome is required")
}
if len(full.SuccessMetrics) == 0 {
add("success_metrics", "at least one success metric is required")
}
}

if ActiveStatuses[e.Status] && strings.TrimSpace(e.Cycle) == "" {
add("cycle", "active item must have a cycle")
}
if ActiveStatuses[e.Status] && (e.Priority == PriorityUnknown || e.Priority == "") {
add("priority", fmt.Sprintf("active item must not have priority %q", e.Priority))
}

for _, dep := range e.Dependencies {
if !idSet[dep] {
add("dependencies", fmt.Sprintf("dependency %q does not reference an existing item", dep))
}
}
for _, rel := range e.RelatedItems {
if !idSet[rel] {
add("related_items", fmt.Sprintf("related_item %q does not reference an existing item", rel))
}
}
return issues
}

func countDistinctItems(issues []ValidationIssue) int {
seen := map[string]bool{}
for _, iss := range issues {
seen[iss.ItemID] = true
}
return len(seen)
}

// RenderValidationMarkdown produces the human-readable validation report.
func RenderValidationMarkdown(r *ValidationReport) string {
var sb strings.Builder
w := func(s string) { sb.WriteString(s + "\n") }

w("# Validation Report")
w("")
if r.Cycle != "" {
w(fmt.Sprintf("> **Cycle:** %s  |  **Generated:** %s", r.Cycle, r.GeneratedAt))
} else {
w(fmt.Sprintf("> **Generated:** %s", r.GeneratedAt))
}
w("")
w(fmt.Sprintf("**Total items:** %d  |  **Passed:** %d  |  **Failed:** %d issues",
r.TotalItems, r.PassCount, r.FailCount))
w("")

if len(r.Issues) == 0 {
w("✅ All items pass validation.")
return sb.String()
}

byItem := map[string][]ValidationIssue{}
order := []string{}
for _, iss := range r.Issues {
if _, seen := byItem[iss.ItemID]; !seen {
order = append(order, iss.ItemID)
}
byItem[iss.ItemID] = append(byItem[iss.ItemID], iss)
}

w("---")
w("")
for _, id := range order {
issues := byItem[id]
title := issues[0].Title
if title == "" {
title = "(no title)"
}
w(fmt.Sprintf("## %s — %s (%s)", id, title, issues[0].Team))
w("")
for _, iss := range issues {
w(fmt.Sprintf("- **%s:** %s", iss.Field, iss.Message))
}
w("")
}
return sb.String()
}

// ValidateAndSave rebuilds the index, runs validation, writes reports to reportsDir, and returns the report.
func ValidateAndSave(baseDir, indexDir, reportsDir, cycle string) (*ValidationReport, error) {
idx, err := Rebuild(baseDir, indexDir)
if err != nil {
return nil, err
}
report := Validate(idx, cycle)
if err := writeValidationReports(reportsDir, report); err != nil {
return report, err
}
return report, nil
}

func writeValidationReports(reportsDir string, report *ValidationReport) error {
if err := os.MkdirAll(reportsDir, 0o755); err != nil {
return err
}
data, _ := json.MarshalIndent(report, "", "  ")
if err := writeAtomic(filepath.Join(reportsDir, "validation_report.json"), data); err != nil {
return err
}
return writeAtomic(filepath.Join(reportsDir, "validation_report.md"), []byte(RenderValidationMarkdown(report)))
}
