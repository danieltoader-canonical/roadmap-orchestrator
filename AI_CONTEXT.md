# AI Context

## Project
`roadmap-orchestrator` (`roadmapai`) — multi-agent roadmap refinement CLI.  
Takes rough planning notes for a task and turns them into structured roadmap epics.

## Architecture
- **Go** hosts the CLI, config, redaction, cost estimation, output writing, and native agent pipeline.
- **Python + CrewAI** runs as a subprocess for the default agent pipeline.
- `--no-crewai` flag uses native Go pipeline (same output structure).
- **Mock mode** activated when `OPENAI_API_KEY` is not set — no LLM calls made.

## Input / Output convention

Each task has a **task ID** (e.g. `CSS-00000`, `ENG-1234`).

**Input:** place all notes/docs for a task in:
```
data/input/<TASK-ID>/
```
Run: `roadmapai refine --input <TASK-ID>`  
The bare task ID is resolved to `data/input/<TASK-ID>/` automatically.  
All `.md`, `.txt`, `.yaml`, `.yml`, `.json` files in the folder are loaded and combined.

**Output:** scoped to the task ID, each run gets a timestamped subdirectory:
```
data/output/<TASK-ID>/run-YYYYMMDD-HHMMSS/
  roadmap_item.json     ← final structured output
  roadmap_item.md       ← Jira-style markdown
  metadata.json         ← run metadata
  notes.md              ← all agent outputs
```

Multiple runs for the same task accumulate in `data/output/<TASK-ID>/`.

## Pipeline phases
1. Load + validate skills (`skills/*.md`)
2. Load all files from `data/input/<TASK-ID>/`, combine with file boundary markers
3. Redact secrets
4. Normalize + optionally summarize (>4000 words)
5. Estimate tokens/cost
6. Run agents: draft → summarize → cross-review → aggregate → revise
7. Synthesize to structured RoadmapItem JSON
8. Validate/repair JSON
9. Write artifacts to `data/output/<TASK-ID>/run-<ts>/`

## Output schema (RoadmapItem)
25 fields: title, summary, problem_statement, desired_outcome, business_value,
customer_impact, technical_scope, non_goals, impacted_components, dependencies,
risks, success_metrics, milestones, qa_strategy, open_questions,
suggested_priority, suggested_cycle_fit, estimated_complexity, confidence_score,
confidence_rationale, assumptions, labels, teams, important_disagreements, source_limitations.

## Key constraints
- All agent prompts in `skills/*.md` — never hardcode in Go or Python.
- Task ID derived from `--input` basename; output always scoped to that ID.
- `synthesizer` always runs last, cannot be disabled.
- Mock mode must work without any environment variables.
