# roadmapai — GitHub Copilot Notes

## Build
```bash
export PATH=$PATH:/usr/local/go/bin
go build -o build/roadmapai ./cmd/roadmapai/
```

## Test
```bash
go test ./...
go vet ./...
```

## Input / Output structure

Input is organised by **task ID** (e.g. `CSS-00000`).
Place all notes, meeting minutes, and documents for a task inside:

```
data/input/<TASK-ID>/
  ├── example.md
  ├── meeting_notes.md
  └── any-other-file.txt
```

Output is written to:

```
data/output/<TASK-ID>/run-YYYYMMDD-HHMMSS/
  ├── roadmap_item.json
  ├── roadmap_item.md
  ├── metadata.json
  └── notes.md
```

The task ID is automatically derived from the `--input` argument basename.

## Run (mock mode — no API key required)
```bash
# Using task ID (resolves data/input/CSS-00000/ automatically)
./build/roadmapai refine --input CSS-00000 --no-crewai

# Using explicit path
./build/roadmapai refine --input ./data/input/CSS-00000 --no-crewai
```

## Run (with CrewAI)
```bash
# One-time setup
~/.local/bin/virtualenv -p python3.13 .venv
.venv/bin/pip install -r requirements.txt
cp .env.example .env
# edit .env: set OPENAI_API_KEY=$(gh auth token)

# Run
./build/roadmapai refine --input CSS-00000
```

## Architecture
- `cmd/roadmapai/` — binary entry point
- `internal/cli/` — Cobra commands and flag definitions
- `internal/orchestrator/` — pipeline coordinator
- `internal/agents/` — native Go agent pipeline (`--no-crewai`)
- `agent_runner.py` — CrewAI subprocess (default mode)
- `skills/` — agent skill files (one `.md` per agent role)
- `data/input/<TASK-ID>/` — task input files
- `data/output/<TASK-ID>/run-<ts>/` — run artifacts

## Key rules
- All agent prompts live in `skills/*.md` — never hardcode prompt text in Go or Python.
- Mock mode works without any environment variables.
- `synthesizer` always runs last and cannot be disabled.
- Task ID is derived from `--input` basename; output always scoped to that ID.
