package output

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/danieltoader-canonical/roadmap-orchestrator/internal/model"
)

// CreateRunDir creates a timestamped run directory inside base/taskID/.
// If taskID is empty, the run directory is placed directly inside base.
func CreateRunDir(base, taskID string) (string, error) {
	ts := time.Now().UTC().Format("20060102-150405")
	var dir string
	if taskID != "" {
		dir = filepath.Join(base, taskID, "run-"+ts)
	} else {
		dir = filepath.Join(base, "run-"+ts)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create run dir %s: %w", dir, err)
	}
	return dir, nil
}

// CreateArtifactsDir returns (and creates) the output directory for a task run.
// Layout: <base>/<taskID>/<runSlug>/  where runSlug matches the run dir name (e.g. run-20260513-162736).
func CreateArtifactsDir(base, taskID, runSlug string) (string, error) {
	var dir string
	switch {
	case taskID != "" && runSlug != "":
		dir = filepath.Join(base, taskID, runSlug)
	case taskID != "":
		dir = filepath.Join(base, taskID)
	default:
		dir = base
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("create artifacts dir %s: %w", dir, err)
	}
	return dir, nil
}

// WriteRunArtifacts writes intermediary files to the run directory.
// These are the files needed to resume later stages: metadata, notes, qa_answers.
func WriteRunArtifacts(runDir string, meta *model.RunMetadata, notes string, qa *model.QAOutputPayload) error {
	// metadata.json
	metaJSON, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal metadata: %w", err)
	}
	if err := WriteAtomic(filepath.Join(runDir, "metadata.json"), metaJSON); err != nil {
		return fmt.Errorf("write metadata.json: %w", err)
	}

	// notes.md (agent drafts summary)
	if notes != "" {
		if err := WriteAtomic(filepath.Join(runDir, "notes.md"), []byte(notes)); err != nil {
			return fmt.Errorf("write notes.md: %w", err)
		}
	}

	// qa_answers.md — human-readable Q&A meeting transcript
	if qa != nil && len(qa.Answers) > 0 {
		qaMD := RenderQAMarkdown(qa)
		if err := WriteAtomic(filepath.Join(runDir, "qa_answers.md"), []byte(qaMD)); err != nil {
			return fmt.Errorf("write qa_answers.md: %w", err)
		}
	}

	return nil
}

// WriteOutputArtifacts writes the final human-readable artifacts to the artifacts directory.
// These files are overwritten on each run and represent the latest result for a task.
func WriteOutputArtifacts(artifactsDir string, item *model.RoadmapItem, qa *model.QAOutputPayload, notes string) error {
	if err := os.MkdirAll(artifactsDir, 0o755); err != nil {
		return fmt.Errorf("create artifacts dir: %w", err)
	}

	// roadmap_item.json — structured output
	itemJSON, err := json.MarshalIndent(item, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal roadmap item: %w", err)
	}
	if err := WriteAtomic(filepath.Join(artifactsDir, "roadmap_item.json"), itemJSON); err != nil {
		return fmt.Errorf("write roadmap_item.json: %w", err)
	}

	// roadmap_item.md — full human-readable roadmap with all sections
	md := RenderJiraMarkdown(item, qa)
	if err := WriteAtomic(filepath.Join(artifactsDir, "roadmap_item.md"), []byte(md)); err != nil {
		return fmt.Errorf("write roadmap_item.md: %w", err)
	}

	// summary.md — brief executive summary
	summary := RenderSummaryMarkdown(item)
	if err := WriteAtomic(filepath.Join(artifactsDir, "summary.md"), []byte(summary)); err != nil {
		return fmt.Errorf("write summary.md: %w", err)
	}

	// notes.md — agent drafts and revisions
	if notes != "" {
		if err := WriteAtomic(filepath.Join(artifactsDir, "notes.md"), []byte(notes)); err != nil {
			return fmt.Errorf("write notes.md: %w", err)
		}
	}

	return nil
}

// WriteArtifacts is kept for backward compatibility; it writes all artifacts to a single directory.
// New code should use WriteRunArtifacts + WriteOutputArtifacts instead.
func WriteArtifacts(dir string, item *model.RoadmapItem, meta *model.RunMetadata, notes string, qa *model.QAOutputPayload) error {
	if err := WriteRunArtifacts(dir, meta, notes, qa); err != nil {
		return err
	}
	return WriteOutputArtifacts(dir, item, qa, notes)
}


// RenderJiraMarkdown renders a RoadmapItem as a human-readable document with section descriptions.
func RenderJiraMarkdown(item *model.RoadmapItem, qa *model.QAOutputPayload) string {
	var sb strings.Builder

	w := func(s string) { sb.WriteString(s + "\n") }
	wl := func(label string, items []string) {
		if len(items) == 0 {
			w("- *(none identified)*")
		} else {
			for _, v := range items {
				w("- " + v)
			}
		}
	}

	// ── Header & executive summary ────────────────────────────────────────────
	w("# " + item.Title)
	w("")
	w(fmt.Sprintf("> **Confidence:** %.0f%%  |  **Priority:** %s  |  **Complexity:** %s  |  **Cycle:** %s",
		item.ConfidenceScore*100, item.SuggestedPriority, item.EstimatedComplexity, item.SuggestedCycleFit))
	w("")
	w(item.Summary)
	w("")

	// ── Problem & Goals ───────────────────────────────────────────────────────
	w("---")
	w("")
	w("## Problem Statement")
	w("*What is broken or missing today? Why does this need to be solved?*")
	w("")
	w(item.ProblemStatement)
	w("")

	w("## Desired Outcome")
	w("*What does success look like from a user or system perspective once this is delivered?*")
	w("")
	w(item.DesiredOutcome)
	w("")

	w("## Business Value")
	w("*Why does this matter to the business? What is the strategic or financial benefit?*")
	w("")
	w(item.BusinessValue)
	w("")

	w("## Customer Impact")
	w("*How does this affect the end user or customer? What pain does it relieve or experience does it improve?*")
	w("")
	w(item.CustomerImpact)
	w("")

	// ── Scope ─────────────────────────────────────────────────────────────────
	w("---")
	w("")
	w("## Technical Scope")
	w("*The specific engineering work that is included in this epic. These are the things the team commits to building.*")
	w("")
	wl("", item.TechnicalScope)
	w("")

	w("## Out of Scope (Non-Goals)")
	w("*Explicitly what this epic does NOT cover. Listing these prevents scope creep and sets clear expectations with stakeholders. If something is not listed here, it may still be out of scope — these are the most commonly assumed items that we want to rule out.*")
	w("")
	wl("", item.NonGoals)
	w("")

	w("## Impacted Components")
	w("*Existing systems, services, packages, or infrastructure that will be modified, extended, or need to be aware of this change.*")
	w("")
	wl("", item.ImpactedComponents)
	w("")

	w("## Dependencies")
	w("*Other teams, epics, services, or external factors that must be in place before or alongside this work. These are blockers or pre-conditions.*")
	w("")
	wl("", item.Dependencies)
	w("")

	// ── Risk & Quality ────────────────────────────────────────────────────────
	w("---")
	w("")
	w("## Risks")
	w("*Things that could go wrong, cause delays, or reduce the quality of the outcome. Each risk should be understood before the work starts.*")
	w("")
	wl("", item.Risks)
	w("")

	w("## Assumptions")
	w("*Facts or conditions we are treating as true for this epic. If any of these turn out to be false, the scope or approach may need to change.*")
	w("")
	wl("", item.Assumptions)
	w("")

	w("## Success Metrics")
	w("*How we will know this epic is done and working correctly. These should be measurable and verifiable.*")
	w("")
	wl("", item.SuccessMetrics)
	w("")

	w("## QA Strategy")
	w("*The testing and validation approach: unit tests, integration tests, load tests, manual verification, rollout checkpoints, etc.*")
	w("")
	wl("", item.QAStrategy)
	w("")

	// ── Delivery ──────────────────────────────────────────────────────────────
	w("---")
	w("")
	w("## Milestones")
	w("*High-level delivery checkpoints or phases. These break the work into reviewable chunks.*")
	w("")
	wl("", item.Milestones)
	w("")

	// ── Meta ──────────────────────────────────────────────────────────────────
	w("---")
	w("")

	if len(item.Labels) > 0 {
		w("## Labels")
		w(strings.Join(item.Labels, "  |  "))
		w("")
	}

	if len(item.Teams) > 0 {
		w("## Teams")
		w(strings.Join(item.Teams, "  |  "))
		w("")
	}

	w("## Important Disagreements")
	w("*Points where agents had significantly different views. These warrant explicit team discussion before finalising the approach.*")
	w("")
	wl("", item.ImportantDisagreements)
	w("")

	w("## Source Limitations")
	w("*Gaps or weaknesses in the input material that may have reduced the quality or completeness of this analysis. Consider addressing these before sprint planning.*")
	w("")
	wl("", item.SourceLimitations)
	w("")

	w("## Confidence")
	w(fmt.Sprintf("**Score:** %.0f%%  — %s", item.ConfidenceScore*100, item.ConfidenceRationale))
	w("")

	// ── Open Questions ────────────────────────────────────────────────────────
	w("---")
	w("")
	w("## Open Questions")
	w("*Unresolved questions that were identified during analysis. These should be answered before or at the start of the sprint.*")
	w("")
	wl("", item.OpenQuestions)
	w("")

	// ── QA Meeting answers ────────────────────────────────────────────────────
	if qa != nil && len(qa.Answers) > 0 {
		w("---")
		w("")
		w("## Open Questions — Agent Answers")
		w("*The multi-agent team discussed and answered each open question below.*")
		w("")
		byQuestion := map[string][]model.QAAnswer{}
		for _, a := range qa.Answers {
			byQuestion[a.Question] = append(byQuestion[a.Question], a)
		}
		for i, q := range qa.Questions {
			w(fmt.Sprintf("### Q%d. %s", i+1, q))
			w("")
			for _, a := range byQuestion[q] {
				w(fmt.Sprintf("**%s:** %s", strings.ReplaceAll(a.Agent, "_", " "), a.Answer))
				w("")
			}
		}
	}

	return sb.String()
}

// RenderQAMarkdown renders QA meeting output as a standalone markdown document.
func RenderQAMarkdown(qa *model.QAOutputPayload) string {
	var sb strings.Builder
	writeLine := func(s string) { sb.WriteString(s + "\n") }

	writeLine("# QA Meeting — Open Questions Answered")
	writeLine("")
	writeLine(fmt.Sprintf("*Run ID: %s | %d questions | %d answers*", qa.RunID, len(qa.Questions), len(qa.Answers)))
	writeLine("")

	byQuestion := map[string][]model.QAAnswer{}
	for _, a := range qa.Answers {
		byQuestion[a.Question] = append(byQuestion[a.Question], a)
	}

	for i, q := range qa.Questions {
		writeLine(fmt.Sprintf("## Q%d. %s", i+1, q))
		writeLine("")
		for _, a := range byQuestion[q] {
			writeLine(fmt.Sprintf("### %s", strings.ReplaceAll(a.Agent, "_", " ")))
			writeLine(a.Answer)
			writeLine("")
		}
		writeLine("---")
		writeLine("")
	}

	return sb.String()
}

// RenderSummaryMarkdown renders a brief executive summary of a RoadmapItem.
// This is intentionally short — one page — suitable for sharing with non-technical stakeholders.
func RenderSummaryMarkdown(item *model.RoadmapItem) string {
	var sb strings.Builder
	w := func(s string) { sb.WriteString(s + "\n") }
	wl := func(items []string, max int) {
		for i, v := range items {
			if i >= max {
				w(fmt.Sprintf("- *… and %d more*", len(items)-max))
				break
			}
			w("- " + v)
		}
	}

	w("# " + item.Title)
	w("")
	w(fmt.Sprintf("> **Priority:** %s  |  **Complexity:** %s  |  **Cycle:** %s  |  **Confidence:** %.0f%%",
		item.SuggestedPriority, item.EstimatedComplexity, item.SuggestedCycleFit, item.ConfidenceScore*100))
	w("")
	w(item.Summary)
	w("")

	w("## Why")
	w(item.ProblemStatement)
	w("")

	w("## What Success Looks Like")
	w(item.DesiredOutcome)
	w("")

	if len(item.TechnicalScope) > 0 {
		w("## Key Technical Work")
		wl(item.TechnicalScope, 5)
		w("")
	}

	if len(item.Risks) > 0 {
		w("## Top Risks")
		wl(item.Risks, 3)
		w("")
	}

	if len(item.OpenQuestions) > 0 {
		w("## Open Questions")
		wl(item.OpenQuestions, 5)
		w("")
	}

	w("---")
	w(fmt.Sprintf("*Confidence: %.0f%% — %s*", item.ConfidenceScore*100, item.ConfidenceRationale))

	return sb.String()
}


func WriteAtomic(path string, data []byte) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("create dir %s: %w", dir, err)
	}

	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return fmt.Errorf("write temp file %s: %w", tmp, err)
	}

	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("rename %s -> %s: %w", tmp, path, err)
	}

	return nil
}
