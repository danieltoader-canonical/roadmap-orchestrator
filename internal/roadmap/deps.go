package roadmap

import (
"fmt"
"os"
"path/filepath"
"strings"
)

// AnalyzeDeps builds a dependency report for all items.
func AnalyzeDeps(items map[string]*StoredItem, reportsDir string) (*DepReport, error) {
idSet := map[string]bool{}
for _, item := range items { if item.ID != "" { idSet[item.ID] = true } }

report := &DepReport{}

// Count dependents (items that depend on each item)
dependentCount := map[string][]string{} // itemID → list of IDs that depend on it

for _, item := range items {
for _, dep := range item.Dependencies {
if !idSet[dep] {
report.Missing = append(report.Missing, DepIssue{ItemID: item.ID, RefID: dep})
} else {
dependentCount[dep] = append(dependentCount[dep], item.ID)
}
}
}

// Items blocked by others (has deps)
for _, item := range items {
if len(item.Dependencies) > 0 {
report.Blocking = append(report.Blocking, DepBlocked{
ItemID:    item.ID,
BlockedBy: item.Dependencies,
})
}
}

// Circular dependency detection (DFS)
report.Circular = detectCycles(items)

// Write report
if err := os.MkdirAll(reportsDir, 0o755); err != nil {
return nil, err
}
_ = writeAtomic(filepath.Join(reportsDir, "dependencies.md"), []byte(renderDepMD(report, dependentCount)))
return report, nil
}

func detectCycles(items map[string]*StoredItem) [][]string {
// Build adjacency
adj := map[string][]string{}
for _, item := range items {
adj[item.ID] = item.Dependencies
}

visited := map[string]bool{}
inStack := map[string]bool{}
var cycles [][]string

var dfs func(id string, path []string)
dfs = func(id string, path []string) {
if inStack[id] {
// Find start of cycle
start := -1
for i, p := range path { if p == id { start = i; break } }
if start >= 0 { cycles = append(cycles, append([]string{}, path[start:]...)) }
return
}
if visited[id] { return }
visited[id] = true
inStack[id] = true
for _, next := range adj[id] { dfs(next, append(path, id)) }
inStack[id] = false
}

for id := range adj { dfs(id, nil) }
return cycles
}

func renderDepMD(r *DepReport, dependentCount map[string][]string) string {
var sb strings.Builder
w := func(s string) { sb.WriteString(s + "\n") }

w("# Dependency Report")
w("")

if len(r.Missing) > 0 {
w("## Missing Dependency References")
w("*These items reference IDs that do not exist in the roadmap.*")
w("")
for _, m := range r.Missing {
w(fmt.Sprintf("- **%s** depends on `%s` (not found)", m.ItemID, m.RefID))
}
w("")
}

if len(r.Circular) > 0 {
w("## Circular Dependencies")
w("*These items form dependency cycles and cannot be ordered.*")
w("")
for _, cycle := range r.Circular {
w(fmt.Sprintf("- %s → %s (cycle)", strings.Join(cycle, " → "), cycle[0]))
}
w("")
}

if len(r.Blocking) > 0 {
w("## Items With Dependencies (blocked)")
w("*These items cannot start until their dependencies are done.*")
w("")
for _, b := range r.Blocking {
w(fmt.Sprintf("- **%s** blocked by: %s", b.ItemID, strings.Join(b.BlockedBy, ", ")))
}
w("")
}

// Items with many dependents (high-value blockers)
w("## Items That Block Others")
w("*These items are depended upon by other items — prioritise them.*")
w("")
any := false
for id, deps := range dependentCount {
if len(deps) >= 2 {
w(fmt.Sprintf("- **%s** is a blocker for: %s", id, strings.Join(deps, ", ")))
any = true
}
}
if !any { w("*(none)*") }
w("")

return sb.String()
}
