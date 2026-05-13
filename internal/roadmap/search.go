package roadmap

import (
"strings"
)

// Search performs a case-insensitive keyword search across key fields of all items.
// Results are returned grouped by team. Optionally filtered by team and cycle.
func Search(items map[string]*StoredItem, query, team, cycle string) map[string][]SearchResult {
q := strings.ToLower(query)
grouped := map[string][]SearchResult{}

for _, item := range items {
if team != "" && !strings.EqualFold(item.Team, team) { continue }
if cycle != "" && !strings.EqualFold(item.Cycle, cycle) { continue }

var matched []string
check := func(field, value string) {
if strings.Contains(strings.ToLower(value), q) {
matched = append(matched, field)
}
}
checkSlice := func(field string, values []string) {
for _, v := range values {
if strings.Contains(strings.ToLower(v), q) {
matched = append(matched, field)
return
}
}
}

check("title", item.Title)
check("summary", item.Summary)
check("problem_statement", item.ProblemStatement)
check("desired_outcome", item.DesiredOutcome)
checkSlice("labels", item.Labels)
checkSlice("risks", item.Risks)
checkSlice("dependencies", item.Dependencies)
checkSlice("success_metrics", item.SuccessMetrics)

if len(matched) > 0 {
t := item.Team
if t == "" { t = "(no team)" }
grouped[t] = append(grouped[t], SearchResult{Item: *item, MatchFields: matched})
}
}
return grouped
}
