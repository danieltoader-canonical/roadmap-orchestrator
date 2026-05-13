package roadmap

import (
"fmt"
"os"
"path/filepath"
"sort"
"strings"
)

// GenerateTeamRoadmaps writes a markdown file per team for the given cycle.
func GenerateTeamRoadmaps(items map[string]*StoredItem, reportsDir, cycle string) error {
teamItems := map[string][]*StoredItem{}
for _, item := range items {
if cycle != "" && !strings.EqualFold(item.Cycle, cycle) { continue }
teamItems[item.Team] = append(teamItems[item.Team], item)
}

teamDir := filepath.Join(reportsDir, "team_roadmaps")
if err := os.MkdirAll(teamDir, 0o755); err != nil {
return err
}

for team, its := range teamItems {
name := sanitizeFilename(team)
if name == "" { name = "unknown-team" }
md := renderTeamRoadmap(team, cycle, its)
if err := writeAtomic(filepath.Join(teamDir, name+".md"), []byte(md)); err != nil {
return err
}
}
return nil
}

func renderTeamRoadmap(team, cycle string, items []*StoredItem) string {
var sb strings.Builder
w := func(s string) { sb.WriteString(s + "\n") }
wl := func(items []string) {
for _, v := range items { w("  - " + v) }
}

header := fmt.Sprintf("# Roadmap: %s", team)
if cycle != "" { header += " — " + cycle }
w(header)
w("")

// Sort by priority
sort.Slice(items, func(i, j int) bool {
return priorityOrder(items[i].Priority) < priorityOrder(items[j].Priority)
})

prioritized := []*StoredItem{}
unprioritized := []*StoredItem{}
for _, item := range items {
if item.Priority == "" || item.Priority == "unknown" {
unprioritized = append(unprioritized, item)
} else {
prioritized = append(prioritized, item)
}
}

if len(prioritized) > 0 {
w("## Prioritized Work")
w("")
for _, item := range prioritized {
w(fmt.Sprintf("### [%s] %s — %s", item.Priority, item.ID, item.Title))
w(fmt.Sprintf("**Status:** %s", item.Status))
w("")
if item.ProblemStatement != "" { w("**Problem:** " + item.ProblemStatement); w("") }
if item.DesiredOutcome != "" { w("**Outcome:** " + item.DesiredOutcome); w("") }
if len(item.Dependencies) > 0 { w("**Dependencies:**"); wl(item.Dependencies); w("") }
if len(item.Risks) > 0 { w("**Risks:**"); wl(item.Risks); w("") }
if len(item.SuccessMetrics) > 0 { w("**Success Metrics:**"); wl(item.SuccessMetrics); w("") }
}
}

if len(unprioritized) > 0 {
w("---")
w("## Unprioritized Items")
w("")
for _, item := range unprioritized {
w(fmt.Sprintf("- **%s**: %s *(status: %s)*", item.ID, item.Title, item.Status))
}
w("")
}

return sb.String()
}

// GenerateGlobalReport writes a cross-team summary report.
func GenerateGlobalReport(items map[string]*StoredItem, reportsDir, cycle string) error {
if err := os.MkdirAll(reportsDir, 0o755); err != nil {
return err
}

idx, _ := Rebuild(ItemsDir, IndexDir)
	var valReport *ValidationReport
	if idx != nil { v := Validate(idx, cycle); valReport = v }
matches, _ := Match(items, reportsDir)
depReport, _ := AnalyzeDeps(items, reportsDir)

md := renderGlobalReport(items, cycle, valReport, matches, depReport)
return writeAtomic(filepath.Join(reportsDir, "global_roadmap.md"), []byte(md))
}

func renderGlobalReport(items map[string]*StoredItem, cycle string, val *ValidationReport, matches []MatchResult, deps *DepReport) string {
var sb strings.Builder
w := func(s string) { sb.WriteString(s + "\n") }

title := "# Global Roadmap Report"
if cycle != "" { title += " — " + cycle }
w(title)
w("")
w(fmt.Sprintf("**Total items:** %d", len(items)))
w("")

// By team
byTeam := map[string][]*StoredItem{}
for _, item := range items { byTeam[item.Team] = append(byTeam[item.Team], item) }
w("## Items by Team")
w("")
teams := sortedKeys(byTeam)
for _, team := range teams {
its := byTeam[team]
w(fmt.Sprintf("### %s (%d items)", team, len(its)))
for _, item := range its {
w(fmt.Sprintf("- [%s] **%s** — %s *(priority: %s, status: %s)*", item.ID, item.Title, item.Cycle, item.Priority, item.Status))
}
w("")
}

// By priority
byPri := map[string][]*StoredItem{}
for _, item := range items { byPri[item.Priority] = append(byPri[item.Priority], item) }
w("## Items by Priority")
w("")
for _, p := range []string{"P0", "P1", "P2", "P3", "unknown", ""} {
if its, ok := byPri[p]; ok {
label := p; if label == "" { label = "(unset)" }
w(fmt.Sprintf("### %s (%d)", label, len(its)))
for _, item := range its {
w(fmt.Sprintf("- [%s] %s (%s)", item.ID, item.Title, item.Team))
}
w("")
}
}

// By label
byLabel := map[string][]*StoredItem{}
for _, item := range items {
for _, l := range item.Labels { byLabel[l] = append(byLabel[l], item) }
}
if len(byLabel) > 0 {
w("## Items by Label")
w("")
for _, label := range sortedKeys(byLabel) {
its := byLabel[label]
w(fmt.Sprintf("### %s (%d)", label, len(its)))
for _, item := range its { w(fmt.Sprintf("- [%s] %s", item.ID, item.Title)) }
w("")
}
}

// Validation issues
if val != nil && len(val.Issues) > 0 {
w("## Validation Issues")
w(fmt.Sprintf("**%d issue(s)** — run `roadmapai validate` for full detail.", len(val.Issues)))
w("")
}

// Cross-team matches
if len(matches) > 0 {
w("## Possible Cross-Team Overlaps")
for _, m := range matches {
if m.ItemA.Team != m.ItemB.Team {
w(fmt.Sprintf("- [%s] %s ↔ [%s] %s (confidence: %s)", m.ItemA.ID, m.ItemA.Title, m.ItemB.ID, m.ItemB.Title, m.Confidence))
}
}
w("")
}

// Dep summary
if deps != nil {
w("## Dependency Summary")
w(fmt.Sprintf("- Missing references: %d", len(deps.Missing)))
w(fmt.Sprintf("- Circular dependencies: %d", len(deps.Circular)))
w(fmt.Sprintf("- Items blocked: %d", len(deps.Blocking)))
w("")
}

// Unprioritized
var unp []*StoredItem
for _, item := range items {
if ActiveStatuses[strings.ToLower(item.Status)] && (item.Priority == "" || item.Priority == "unknown") {
unp = append(unp, item)
}
}
if len(unp) > 0 {
w("## Unprioritized Active Work")
for _, item := range unp {
w(fmt.Sprintf("- [%s] %s (%s)", item.ID, item.Title, item.Team))
}
w("")
}

return sb.String()
}

func priorityOrder(p string) int {
switch p {
case "P0": return 0
case "P1": return 1
case "P2": return 2
case "P3": return 3
default: return 99
}
}

func sortedKeys[V any](m map[string]V) []string {
keys := make([]string, 0, len(m))
for k := range m { keys = append(keys, k) }
sort.Strings(keys)
return keys
}
