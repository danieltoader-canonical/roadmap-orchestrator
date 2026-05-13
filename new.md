Below is a clean requirements set for the rest of **roadmap-orchestrator**, assuming epic refinement already exists.

```text
Project: roadmap-orchestrator

Current completed capability:
- Refine rough ideas into structured roadmap epics using AI agents.

Next scope:
Build the local roadmap orchestration layer without external services or external infrastructure.

No external requirements:
- No Neo4j
- No database server
- No cloud storage
- No Jira integration
- No Google integration
- No web UI required
- No embeddings API required for MVP
- Everything should work from local files
```

## 1. Local roadmap item storage

Requirements:

```text
The tool must store refined roadmap items locally.

Use:
- JSON for machine-readable storage
- Markdown for human-readable output

Directory structure:
data/
  roadmap_items/
    livepatch/
      item-001.json
      item-001.md
    kernel/
    security/
  reports/
  indexes/
```

Each roadmap item must include:

```json
{
  "id": "",
  "title": "",
  "team": "",
  "summary": "",
  "problem_statement": "",
  "desired_outcome": "",
  "priority": "",
  "cycle": "",
  "status": "",
  "labels": [],
  "dependencies": [],
  "related_items": [],
  "risks": [],
  "success_metrics": [],
  "source_files": []
}
```

---

## 2. Roadmap item registry

Requirements:

```text
The tool must maintain a local index of all roadmap items.

Command:
roadmapai index rebuild

Output:
data/indexes/roadmap_index.json
```

The index should support:

```text
- list all items
- list items by team
- list items by cycle
- list items by priority
- list items by label
- find missing required fields
```

---

## 3. Roadmap validation

Requirements:

```text
The tool must validate roadmap quality and planning consistency.
```

Command:

```bash
roadmapai validate --cycle 2026-H2
```

Validation rules:

```text
- every item must have a title
- every item must have a team
- every item must have a problem statement
- every item must have a desired outcome
- every item must have a priority
- every active item must belong to the selected cycle
- every item must have at least one success metric
- every item must have a status
- dependencies must reference existing roadmap item IDs
- related_items must reference existing roadmap item IDs
```

Output:

```text
data/reports/validation_report.md
data/reports/validation_report.json
```

---

## 4. Local search

Requirements:

```text
The tool must support simple local search without embeddings.
```

Command:

```bash
roadmapai search "security"
roadmapai search "regression" --team livepatch
roadmapai search "confidence" --cycle 2026-H2
```

Search should check:

```text
- title
- summary
- problem statement
- desired outcome
- labels
- risks
- dependencies
- success metrics
```

Output should group results by team.

---

## 5. Similarity detection without embeddings

Requirements:

```text
The tool must detect possibly related roadmap items using local heuristics.
```

Command:

```bash
roadmapai match
```

Initial matching logic:

```text
- shared labels
- shared components
- shared keywords
- overlapping dependencies
- similar titles
- repeated phrases
```

Output:

```text
data/reports/possible_matches.md
```

Each match should include:

```text
- item A
- item B
- teams
- reason for match
- confidence: low / medium / high
```

---

## 6. Dependency report

Requirements:

```text
The tool must generate a local dependency report.
```

Command:

```bash
roadmapai dependencies
```

Report should show:

```text
- item dependencies
- missing dependency references
- circular dependencies if detectable
- items blocking other items
- items with many dependents
```

Output:

```text
data/reports/dependencies.md
```

---

## 7. Team roadmap generation

Requirements:

```text
The tool must generate a roadmap view for each team.
```

Command:

```bash
roadmapai generate-roadmaps --cycle 2026-H2
```

Output:

```text
data/reports/team_roadmaps/livepatch.md
data/reports/team_roadmaps/kernel.md
data/reports/team_roadmaps/security.md
```

Each team roadmap should include:

```text
- cycle
- team name
- prioritized roadmap items
- problem/outcome summary
- dependencies
- risks
- success metrics
- open questions
- unprioritized items
```

---

## 8. Global roadmap report

Requirements:

```text
The tool must generate a cross-team roadmap summary.
```

Command:

```bash
roadmapai report --cycle 2026-H2
```

Output:

```text
data/reports/global_roadmap.md
```

Include:

```text
- roadmap items by team
- roadmap items by priority
- roadmap items by label
- dependency summary
- possible cross-team overlaps
- validation issues
- unprioritized work
```

---

## 9. Status model

Use a simple status model:

```text
proposed
refined
prioritized
accepted
deferred
done
archived
```

Validation rule:

```text
Only proposed/refined/prioritized/accepted items are considered active.
```

---

## 10. Priority model

Use:

```text
P0 = urgent / critical
P1 = high priority
P2 = important
P3 = nice to have
unknown = not prioritized
```

Validation rule:

```text
No active item should have priority = unknown.
```

---

## 11. CLI commands summary

```bash
roadmapai refine
roadmapai index rebuild
roadmapai list
roadmapai search
roadmapai match
roadmapai validate
roadmapai dependencies
roadmapai generate-roadmaps
roadmapai report
roadmapai version
```

---

## MVP definition of done

```text
The project is complete when:

1. A refined epic can be saved as a roadmap item.
2. Roadmap items can be indexed locally.
3. Items can be listed and searched.
4. Items can be validated against a planning cycle.
5. Possible related items can be detected without external services.
6. Team roadmap markdown files can be generated.
7. A global roadmap report can be generated.
8. Everything runs locally from files.
```

Final project framing:

```text
roadmap-orchestrator is a local-first AI-assisted roadmap planning tool. It starts with AI-refined epics, then organizes, validates, searches, links, and reports on roadmap items across engineering teams without requiring external infrastructure.
```
