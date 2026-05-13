# roadmap-orchestrator

A **local-first AI-assisted roadmap planning tool** for engineering teams. It does two things:

1. **Refine** — transforms rough planning notes, meeting minutes, and task descriptions into fully-structured roadmap epics using a multi-agent AI pipeline.
2. **Manage** — indexes, validates, searches, links, and reports on all your roadmap items locally — no external services required.

## What it does

### Refine pipeline
You give it a folder of messy input (meeting notes, Slack summaries, design docs, ticket descriptions). Five specialist AI agents — **Architect**, **Developer A**, **Developer B**, **Product Owner**, and **QA** — independently analyse the input, cross-review each other's drafts, revise based on feedback, and then a **Synthesizer** merges everything into a single structured JSON document. A **QA meeting** follows where agents answer any remaining open questions, and a final **post-QA synthesis** incorporates those answers to raise the confidence score.

The result is a fully specified roadmap item with: problem statement, desired outcome, business value, customer impact, technical scope, non-goals, risks, assumptions, success metrics, milestones, QA strategy, open questions, and a confidence score with rationale.

### Local roadmap management
Once epics are refined, store them locally and manage the full roadmap without any external infrastructure:

- **Save** refined epics to a structured local store (`data/roadmap_items/<team>/`)
- **List & search** items by team, cycle, priority, or label
- **Validate** items against planning rules (required fields, active cycle, priority)
- **Detect** possibly related items across teams using heuristic matching
- **Analyse** dependencies: missing references, circular deps, high-impact blockers
- **Generate** per-team roadmap markdown files
- **Report** cross-team global roadmap summaries

---

## Pipeline stages

```
Input notes
    │
    ▼
[1] CrewAI drafts       — 5 agents draft independently (parallel)
    │
    ▼
[2] Cross-reviews       — each agent reviews others (parallel pairs)
    │
    ▼
[3] Revisions           — each agent revises based on feedback (parallel)
    │
    ▼
[4] Synthesis           — synthesizer merges all revisions into JSON
    │
    ▼
[5] QA meeting          — 2 agents per open question, batched (parallel)
    │
    ▼
[6] Post-QA synthesis   — improved JSON incorporating QA answers
    │
    ▼
Output artifacts
```

---

## Setup

### 1. Prerequisites

```bash
# Go 1.21+
export PATH=$PATH:/usr/local/go/bin

# Python 3.13 venv for CrewAI
python3.13 -m virtualenv .venv
source .venv/bin/activate
pip install -r requirements.txt
```

### 2. Build

```bash
go build -o build/roadmapai ./cmd/roadmapai
```

### 3. Configure LLM provider

Copy `.env.example` to `.env` and fill in your credentials:

```bash
cp .env.example .env
```

**GitHub Copilot (recommended — unlimited, no extra cost):**
```bash
OPENAI_API_KEY=$(gh auth token)   # refresh when token expires (~8h)
OPENAI_BASE_URL=https://api.githubcopilot.com
OPENAI_MODEL=openai/claude-sonnet-4.6
OPENAI_REVIEW_MODEL=openai/gpt-4o-mini
OPENAI_SYNTHESIZER_MODEL=openai/claude-sonnet-4.6
```

**OpenRouter / direct OpenAI:** see `.env.example` for options 2 and 3.

---

## Input

Create a folder under `data/input/<TASK-ID>/` and put any combination of:

| File | Purpose |
|------|---------|
| `meeting_notes_*.md` | Raw meeting transcripts |
| `details.md` | Task description or Jira ticket content |
| `application_code_context.md` | Relevant existing codebase context |
| Any `.md` / `.txt` file | Additional context the agents should know |

Example:
```
data/input/CSS-00001/
  meeting_notes_1.md
  details.md
  application_code_context.md
```

---

## Running

### Full refine run

```bash
./build/roadmapai refine --input CSS-00001
```

### Useful flags

| Flag | Description |
|------|-------------|
| `--input <TASK-ID>` | Task ID — resolves to `data/input/<TASK-ID>/` |
| `--verbose` | Print per-step progress from each agent |
| `--skip-reviews` | Skip phase 2 (reviews) — faster, lower quality |
| `--max-reviews N` | Run at most N review pairs |
| `--timeout 30m` | Overall timeout (default: 30m) |
| `--dry-run` | Print cost estimate, make no LLM calls |
| `--no-crewai` | Use native Go pipeline instead of CrewAI |
| `--model MODEL` | Override the draft/review model |
| `--synth-model MODEL` | Override the synthesizer model |
| `--artifacts-dir DIR` | Where to write final output (default: `./data/output`) |
| `--out DIR` | Where to write run intermediary files (default: `./data/runs`) |

### Resume flags — skip completed stages

All resume flags accept either a **run directory** or a **specific file** inside it.

| Flag | Skips | Runs |
|------|-------|------|
| `--from-crewai-run <dir>` | CrewAI pipeline | Synthesis → QA → post-QA → output |
| `--from-synth-run <dir>` | Pipeline + synthesis | QA meeting → post-QA → output |
| `--from-qa-run <dir>` | Pipeline + synthesis + QA | Post-QA synthesis → output |
| `--from-run <dir>` | Everything | Re-renders output files only (zero LLM calls) |

Example — resume after synthesis:
```bash
./build/roadmapai refine --from-synth-run data/runs/CSS-00001/run-20260513-142854/
```

---

## File layout

### Intermediary files (run directory)
Saved under `data/runs/<TASK-ID>/<run-timestamp>/` — kept for resuming.

| File | Contents |
|------|---------|
| `crewai_input.json` | Input payload sent to the CrewAI pipeline |
| `crewai_output.json` | Raw output from CrewAI (drafts, reviews, revisions) |
| `synth_output.json` | Synthesized roadmap item JSON (after stage 4) |
| `qa_output.json` | Agent answers to open questions (after stage 5) |
| `revised_output.json` | Improved roadmap item after post-QA synthesis (stage 6) |
| `qa_answers.md` | Human-readable QA meeting transcript |
| `notes.md` | Agent drafts and revisions |
| `metadata.json` | Run metadata: timing, models used, token counts |

### Final output
Saved under `data/output/<TASK-ID>/<run-timestamp>/` — overwritten on each run.

| File | Contents |
|------|---------|
| `roadmap_item.json` | Structured roadmap item (machine-readable) |
| `roadmap_item.md` | Full human-readable epic with all sections and QA answers |
| `summary.md` | One-page executive summary |
| `notes.md` | Agent drafts and revisions |

---

## Local roadmap management

After refining epics, save them to the local store and manage your roadmap entirely from files.

### Data layout

```
data/
  roadmap_items/
    livepatch/
      item-001.json
      item-001.md
    kernel/
    security/
  indexes/
    roadmap_index.json
  reports/
    validation_report.md
    validation_report.json
    possible_matches.md
    dependencies.md
    global_roadmap.md
    team_roadmaps/
      livepatch.md
      kernel.md
```

### Roadmap item schema

Each item stored in `data/roadmap_items/<team>/item-NNN.json`:

```json
{
  "id": "item-001",
  "title": "...",
  "team": "livepatch",
  "summary": "...",
  "problem_statement": "...",
  "desired_outcome": "...",
  "priority": "P1",
  "cycle": "2026-H2",
  "status": "refined",
  "labels": [],
  "dependencies": [],
  "related_items": [],
  "risks": [],
  "success_metrics": [],
  "source_files": []
}
```

**Priority model:** `P0` (critical) · `P1` (high) · `P2` (important) · `P3` (nice-to-have) · `unknown`

**Status model:** `proposed` → `refined` → `prioritized` → `accepted` → `deferred` / `done` / `archived`

Active statuses (count toward a planning cycle): `proposed`, `refined`, `prioritized`, `accepted`

### Commands

#### Save a refined epic

```bash
# Save roadmap_item.json from a refine run into the local store
./build/roadmapai save --input data/output/CSS-00001/<timestamp>/roadmap_item.json
./build/roadmapai save --input data/output/CSS-00001/<timestamp>/roadmap_item.json --team livepatch

# Rebuild the index after saving
./build/roadmapai index rebuild
```

#### List and search

```bash
# List all items
./build/roadmapai list

# Filter
./build/roadmapai list --team livepatch
./build/roadmapai list --cycle 2026-H2 --priority P0

# Full-text search (checks title, summary, problem, outcome, labels, risks, metrics)
./build/roadmapai search "security"
./build/roadmapai search "regression" --team livepatch
./build/roadmapai search "confidence" --cycle 2026-H2
```

#### Validate

```bash
# Validate all items
./build/roadmapai validate

# Validate active items for a specific cycle
./build/roadmapai validate --cycle 2026-H2
```

Validation checks: required fields (title, team, problem, outcome, priority, status, success metrics), active items must have a cycle, active items must not have `unknown` priority, all dependency and related_item IDs must exist.

Output: `data/reports/validation_report.md` and `validation_report.json`

#### Similarity detection

```bash
# Find possibly related items using shared labels, keywords, dependencies
./build/roadmapai match
```

Output: `data/reports/possible_matches.md` — each match shows both items, teams, reasons, and confidence (low / medium / high).

#### Dependency analysis

```bash
./build/roadmapai dependencies
```

Output: `data/reports/dependencies.md` — shows missing references, circular dependency cycles, items that block others, and high-impact blockers.

#### Generate team roadmaps

```bash
./build/roadmapai generate-roadmaps
./build/roadmapai generate-roadmaps --cycle 2026-H2
```

Output: one markdown file per team in `data/reports/team_roadmaps/` — prioritized items with problem/outcome summaries, risks, success metrics, and dependencies.

#### Global report

```bash
./build/roadmapai report
./build/roadmapai report --cycle 2026-H2
```

Output: `data/reports/global_roadmap.md` — items by team, by priority, by label, dependency summary, cross-team overlaps, validation issues, unprioritized work.

### Typical workflow

```bash
# 1. Refine a rough epic
./build/roadmapai refine --input CSS-00001

# 2. Save the output epic to the local store
./build/roadmapai save --input data/output/CSS-00001/<timestamp>/roadmap_item.json

# 3. Rebuild the index
./build/roadmapai index rebuild

# 4. Validate the roadmap for the upcoming cycle
./build/roadmapai validate --cycle 2026-H2

# 5. Detect overlaps across teams
./build/roadmapai match

# 6. Generate team views
./build/roadmapai generate-roadmaps --cycle 2026-H2

# 7. Generate the global summary
./build/roadmapai report --cycle 2026-H2
```

---

## Agents

| Agent | Role |
|-------|------|
| `architect` | System design, technical architecture, scalability |
| `developer_a` | Backend implementation, APIs, data models |
| `developer_b` | Frontend, integration, developer experience |
| `product_owner` | Business value, user stories, acceptance criteria |
| `qa` | Testing strategy, edge cases, risk identification |
| `synthesizer` | Merges all agent outputs into the final JSON |

Agent skills are defined in `skills/*.md` — edit these to change each agent's persona and instructions.

---

## Environment variables

| Variable | Default | Description |
|----------|---------|-------------|
| `OPENAI_API_KEY` | — | API key (or `gh auth token` for Copilot) |
| `OPENAI_BASE_URL` | `https://api.openai.com/v1` | LLM endpoint |
| `OPENAI_MODEL` | `gpt-4o-mini` | Model for drafts, reviews, revisions |
| `OPENAI_REVIEW_MODEL` | (same as model) | Override model for review phase |
| `OPENAI_SYNTHESIZER_MODEL` | (same as model) | Override model for synthesis |
| `OPENAI_FALLBACK_MODEL` | — | Fallback model on retry |
| `MAX_CRITIQUES_PER_REVIEW` | `5` | Max critique points per review |
| `MAX_REVIEWS` | `0` (all) | Max review pairs to run |

