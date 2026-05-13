# roadmapai — Claude Notes

## Project
Go CLI + Python CrewAI multi-agent roadmap refinement tool.

## Key files
- `internal/orchestrator/orchestrator.go` — main pipeline
- `internal/agents/agents.go` — native Go pipeline (--no-crewai)
- `agent_runner.py` — Python CrewAI subprocess
- `internal/model/model.go` — all shared structs
- `skills/*.md` — agent skill files

## Input / Output convention

**Input:** task ID maps to a folder containing all notes for that task.

```
data/input/<TASK-ID>/      ← drop all notes/docs here
  meeting_notes.md
  requirements.md
  ...
```

Run with: `roadmapai refine --input CSS-00000`  
The bare task ID is resolved to `data/input/CSS-00000/` automatically.

**Output:** scoped by task ID, each run gets a timestamped subdirectory.

```
data/output/<TASK-ID>/run-YYYYMMDD-HHMMSS/
  roadmap_item.json   ← structured RoadmapItem (25 fields)
  roadmap_item.md     ← Jira-style markdown
  metadata.json       ← run metadata
  notes.md            ← all agent drafts/revisions
```

## Mock mode
No API key → uses MockClient → returns [MOCK] output.
Synthesizer mock returns complete valid RoadmapItem JSON.

## How to run
```bash
# Mock (no API key)
go run ./cmd/roadmapai/... refine --input CSS-00000 --no-crewai

# With CrewAI + Copilot
export OPENAI_API_KEY=$(gh auth token)
export OPENAI_BASE_URL=https://api.githubcopilot.com
export OPENAI_MODEL=claude-sonnet-4.6
export OPENAI_SYNTHESIZER_MODEL=claude-opus-4.6
go run ./cmd/roadmapai/... refine --input CSS-00000
```
