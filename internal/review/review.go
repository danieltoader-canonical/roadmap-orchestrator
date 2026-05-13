package review

import (
	"strings"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
)

// Aggregate collects all reviews of targetAgent, deduplicates critiques, and returns a summary.
func Aggregate(reviews []model.AgentReview, targetAgent string, maxCritiques int) model.ReviewSummary {
	var allCritiques []string
	var disagreements []string
	var contentParts []string

	for _, r := range reviews {
		if r.ReviewedAgent != targetAgent {
			continue
		}
		allCritiques = append(allCritiques, r.Critiques...)
		contentParts = append(contentParts, r.Content)
	}

	topCritiques := deduplicate(allCritiques, maxCritiques)

	return model.ReviewSummary{
		TargetAgent:  targetAgent,
		TopCritiques: topCritiques,
		Disagreements: disagreements,
		Content:      strings.Join(contentParts, "\n\n---\n\n"),
	}
}

// ParseCritiques extracts numbered or bulleted critiques from review content.
func ParseCritiques(content string) []string {
	lines := strings.Split(content, "\n")
	var critiques []string
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		// Match numbered items: "1. " or "- " or "* "
		if len(line) > 2 {
			if (line[0] >= '1' && line[0] <= '9' && line[1] == '.') ||
				line[0] == '-' || line[0] == '*' {
				text := strings.TrimSpace(line[2:])
				if text != "" {
					critiques = append(critiques, text)
				}
			}
		}
	}
	return critiques
}

// deduplicate removes duplicate critiques (case-insensitive, trimmed) and returns up to max.
func deduplicate(critiques []string, max int) []string {
	seen := map[string]bool{}
	var result []string
	for _, c := range critiques {
		key := strings.ToLower(strings.TrimSpace(c))
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		result = append(result, c)
		if max > 0 && len(result) >= max {
			break
		}
	}
	return result
}
