# Provider Configuration Guide

`roadmapai` works with any OpenAI-compatible API. Set `OPENAI_BASE_URL` and `OPENAI_MODEL` to switch providers.

---

## Option 1: GitHub Copilot — Best Setup (Unlimited)

Requires an active GitHub Copilot subscription and the [GitHub CLI](https://cli.github.com/).

```bash
# Get your token
gh auth token

# Or set inline for a single run:
OPENAI_API_KEY=$(gh auth token) go run ./cmd/roadmapai/... refine --input ./data/input/example.md
```

### Recommended `.env` (best quality + smart tiering)

```
OPENAI_API_KEY=<gh auth token>
OPENAI_BASE_URL=https://api.githubcopilot.com
OPENAI_MODEL=claude-sonnet-4.6
OPENAI_REVIEW_MODEL=gpt-4o-mini
OPENAI_SYNTHESIZER_MODEL=claude-opus-4.6
OPENAI_FALLBACK_MODEL=gpt-4o
```

### Why this tiering?

| Phase | Model | Reason |
|---|---|---|
| Drafts (×5 parallel) | `claude-sonnet-4.6` | Deep role analysis — needs quality reasoning |
| Cross-reviews (×20 parallel) | `gpt-4o-mini` | 20 calls (N×N−1), speed matters, critiques are focused |
| Revisions (×5 parallel) | `claude-sonnet-4.6` | Incorporating peer feedback needs nuance |
| Synthesis (×1) | `claude-opus-4.6` | Hardest task: merges everything into final structured JSON |
| Fallback (retry) | `gpt-4o` | Reliable, widely available |

### All available Copilot models (verified May 2026)

| Model | Best for |
|---|---|
| `claude-opus-4.6` | 🏆 Best — synthesis, complex reasoning |
| `claude-sonnet-4.6` | Great quality + speed — drafts, revisions |
| `claude-sonnet-4.5` | Previous generation Sonnet |
| `claude-opus-4.5` | Previous generation Opus |
| `claude-haiku-4.5` | Fast Claude — reviews, summaries |
| `gpt-5.4` | Flagship GPT — synthesis alternative |
| `gpt-5.4-mini` | Fast GPT-5 — reviews |
| `gpt-4o` | Reliable — fallback |
| `gpt-4o-mini` | Fast + cheap — cross-reviews |
| `gpt-4.1` | Strong coding model |
| `gemini-2.5-pro` | Google flagship |

> **Token expiry:** Copilot tokens expire every ~8h. Refresh with `export OPENAI_API_KEY=$(gh auth token)`.

---

## Option 2: OpenRouter ($50 budget)

Get a key at [openrouter.ai/keys](https://openrouter.ai/keys).

```
OPENAI_API_KEY=<your-openrouter-key>
OPENAI_BASE_URL=https://openrouter.ai/api/v1
OPENAI_MODEL=anthropic/claude-sonnet-4-5
OPENAI_REVIEW_MODEL=anthropic/claude-3-haiku        # $1.25/1M — for 20 review calls
OPENAI_SYNTHESIZER_MODEL=anthropic/claude-opus-4-5  # premium for synthesis only
OPENAI_FALLBACK_MODEL=openai/gpt-4o
```

**Budget estimate per run (5 agents, summary review mode):**
- ~55k tokens total
- With haiku reviews + sonnet drafts + opus synthesis ≈ **$0.15–0.40/run**
- $50 budget ≈ **125–330 runs**

---

## Option 3: Direct OpenAI

```
OPENAI_API_KEY=sk-...
OPENAI_BASE_URL=https://api.openai.com/v1
OPENAI_MODEL=gpt-4o
OPENAI_REVIEW_MODEL=gpt-4o-mini
OPENAI_SYNTHESIZER_MODEL=gpt-4o
```

---

## Troubleshooting

| Symptom | Cause | Fix |
|---|---|---|
| `[MOCK]` in all outputs | `OPENAI_API_KEY` not set | Set the key in `.env` |
| `401 Unauthorized` | Expired Copilot token | Re-run `gh auth token` |
| `404` on Copilot | Wrong base URL | Use `https://api.githubcopilot.com` (no `/v1`) |
| `model not found` | Model name wrong | Use exact IDs from table above (e.g. `claude-opus-4.6` not `claude-opus`) |
| Synthesizer returns non-JSON | Model drifted | Auto-repair triggers; check `raw/synthesizer_output.raw.txt` |
