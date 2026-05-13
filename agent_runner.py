#!/usr/bin/env python3
"""
agent_runner.py — CrewAI multi-phase agent pipeline.
Invoked by roadmapai Go binary as a subprocess.

Usage:
    python agent_runner.py --input-json <path> --output-json <path>
"""
import argparse
import json
import os
import sys
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from pathlib import Path


def _info(msg: str):
    """Always print — used for who/what/how-many progress."""
    ts = time.strftime("%H:%M:%S")
    print(f"[agent_runner] {ts} {msg}", file=sys.stderr, flush=True)


def _progress(msg: str, verbose: bool = True):
    """Print only when verbose — used for internal detail lines."""
    if verbose:
        _info(msg)


def load_skill(skills_dir: str, agent_name: str) -> str:
    path = Path(skills_dir) / f"{agent_name}.md"
    if not path.exists():
        return f"# Role: {agent_name.replace('_', ' ').title()}\n\nNo skill file found."
    return path.read_text()


def mock_output(agents: list) -> dict:
    drafts = {}
    reviews = {}
    revisions = {}
    for agent in agents:
        drafts[agent] = (
            f"[MOCK] Draft from {agent}.\n\n"
            f"## Summary\nThis is a mock draft.\n\n"
            f"## Findings\n- Mock finding 1\n- Mock finding 2\n\n"
            f"## Risks\n- Mock risk\n\n"
            f"## Assumptions\n- Mock assumption\n\n"
            f"## Open Questions\n- Mock question\n\n"
            f"## Recommendations\n- Mock recommendation"
        )
        revisions[agent] = (
            f"[MOCK] Revision from {agent}.\n\n"
            f"## Summary\nThis is a mock revision.\n\n"
            f"## Findings\n- Mock finding 1 (revised)\n- Mock finding 2 (revised)\n\n"
            f"## Risks\n- Mock risk (reviewed)\n\n"
            f"## Assumptions\n- Mock assumption (confirmed)\n\n"
            f"## Open Questions\n- Mock question (addressed)\n\n"
            f"## Recommendations\n- Mock recommendation (final)"
        )
    for i, reviewer in enumerate(agents):
        for j, reviewed in enumerate(agents):
            if i != j:
                key = f"{reviewer}__reviews__{reviewed}"
                reviews[key] = (
                    f"[MOCK] Review by {reviewer} of {reviewed}.\n\n"
                    f"## Critiques\n1. Mock critique 1\n2. Mock critique 2\n\n"
                    f"## Recommendations\n- Mock recommendation\n\n"
                    f"## Missing Risks\n- None identified in mock mode"
                )
    return {
        "drafts": drafts,
        "reviews": reviews,
        "revisions": revisions,
        "token_usage": {"total": 0, "by_phase": {}},
    }


def run_crewai(payload: dict) -> dict:
    try:
        from crewai import Agent, Task, Crew, Process
        from crewai.llm import LLM
    except ImportError:
        print("[agent_runner] crewai not installed, falling back to mock mode", file=sys.stderr)
        return mock_output(payload["agents"])

    api_key = os.environ.get("OPENAI_API_KEY", "")
    if not api_key:
        return mock_output(payload["agents"])

    cfg = payload["config"]
    base_url = cfg.get("base_url", "https://api.openai.com/v1")
    model = cfg.get("model", "gpt-4o-mini")
    skills_dir = payload["skills_dir"]
    agents_list = payload["agents"]
    input_text = payload["input_text"]
    max_reviews = cfg.get("max_reviews", 0)
    skip_reviews = cfg.get("skip_reviews", False)
    review_mode = cfg.get("review_mode", "summary")
    max_critiques = cfg.get("max_critiques_per_review", 5)
    verbose = cfg.get("verbose", False)

    os.environ["OPENAI_API_KEY"] = api_key
    os.environ["OPENAI_BASE_URL"] = base_url

    # litellm (used by CrewAI) routes model names to their native provider by default.
    # Prefix with "openai/" to force OpenAI-compatible routing through the custom base_url.
    # - GitHub Copilot: model="claude-sonnet-4.6" → "openai/claude-sonnet-4.6"
    # - OpenRouter: models already have a "/" (e.g. "anthropic/claude-3.5-sonnet") — leave unchanged
    # - OpenAI direct: no prefix needed
    litellm_model = model
    if "openai.com" not in base_url and "/" not in model:
        litellm_model = f"openai/{model}"

    print(f"[agent_runner] base_url={base_url} model={litellm_model}", file=sys.stderr, flush=True)

    _info(f"initializing LLM ({litellm_model})")
    llm_instance = LLM(model=litellm_model, base_url=base_url, api_key=api_key)

    # Helper: run a single-agent task and return raw string output
    def _run_task(agent: "Agent", task: "Task") -> str:
        crew = Crew(agents=[agent], tasks=[task], process=Process.sequential, verbose=verbose)
        result = crew.kickoff()
        if hasattr(result, "tasks_output") and result.tasks_output:
            return str(result.tasks_output[0].raw)
        return str(result.raw) if hasattr(result, "raw") else str(result)

    # ── Phase 1: Drafts — all agents in parallel ──────────────────────────────
    _info(f"Phase 1/3 — DRAFT  ({len(agents_list)} agents in parallel)")
    phase1_start = time.time()
    completed_p1 = [0]

    def _draft_one(agent_name: str) -> tuple:
        t = time.time()
        skill_content = load_skill(skills_dir, agent_name)
        agent = Agent(
            role=agent_name.replace("_", " ").title(),
            goal="Analyze the roadmap input from your perspective as defined in your skill file.",
            backstory=skill_content,
            llm=llm_instance,
            verbose=verbose,
        )
        task = Task(
            description=(
                f"Review and analyze this roadmap input:\n\n{input_text}\n\n"
                f"Produce structured output as specified in your role."
            ),
            agent=agent,
            expected_output="Structured markdown analysis with all required sections.",
        )
        draft_text = _run_task(agent, task)
        completed_p1[0] += 1
        _info(f"  ✓ [{completed_p1[0]}/{len(agents_list)}] draft done: {agent_name} ({time.time()-t:.1f}s)")
        return agent_name, agent, draft_text

    with ThreadPoolExecutor(max_workers=len(agents_list)) as pool:
        futures_p1 = {pool.submit(_draft_one, name): name for name in agents_list}
        _info(f"  → submitted {len(agents_list)} draft tasks, waiting…")
        crewai_agents = {}
        drafts = {}
        for fut in as_completed(futures_p1):
            name, agent_obj, draft_text = fut.result()
            crewai_agents[name] = agent_obj
            drafts[name] = draft_text

    _info(f"Phase 1 done in {time.time()-phase1_start:.1f}s  ({len(drafts)} drafts)")

    # ── Phase 2: Cross-reviews — all pairs in parallel ─────────────────────────
    all_review_pairs = [
        (reviewer, reviewed)
        for reviewer in agents_list
        for reviewed in agents_list
        if reviewer != reviewed
    ]
    reviews: dict = {}
    if skip_reviews:
        _info("Phase 2/3 — REVIEW  skipped (--skip-reviews)")
    else:
        if max_reviews and max_reviews < len(all_review_pairs):
            review_pairs = all_review_pairs[:max_reviews]
        else:
            review_pairs = all_review_pairs

        _info(f"Phase 2/3 — REVIEW  ({len(review_pairs)} pairs in parallel, mode={review_mode})")
        phase2_start = time.time()
        completed_p2 = [0]
        n_reviews = len(review_pairs)

        review_input: dict = {}
        for agent_name in agents_list:
            d = drafts[agent_name]
            review_input[agent_name] = (d[:500] + "...") if review_mode == "summary" and len(d) > 500 else d

        def _review_one(reviewer: str, reviewed: str) -> tuple:
            t = time.time()
            agent = crewai_agents[reviewer]
            task = Task(
                description=(
                    f"As {reviewer}, review this draft from {reviewed} and provide "
                    f"up to {max_critiques} critiques:\n\n{review_input[reviewed]}"
                ),
                agent=agent,
                expected_output=f"Up to {max_critiques} structured critiques with recommendations.",
            )
            text = _run_task(agent, task)
            completed_p2[0] += 1
            _info(
                f"  ✓ [{completed_p2[0]}/{n_reviews}] review done: {reviewer} → {reviewed} ({time.time()-t:.1f}s)"
                f"  — {n_reviews - completed_p2[0]} left"
            )
            return f"{reviewer}__reviews__{reviewed}", text

        with ThreadPoolExecutor(max_workers=min(n_reviews, len(agents_list) * 2)) as pool:
            futures_p2 = [pool.submit(_review_one, r, ed) for r, ed in review_pairs]
            _info(f"  → submitted {n_reviews} review tasks, waiting…")
            for fut in as_completed(futures_p2):
                key, text = fut.result()
                reviews[key] = text

        _info(f"Phase 2 done in {time.time()-phase2_start:.1f}s")

    # ── Phase 3: Revisions — all agents in parallel ───────────────────────────
    _info(f"Phase 3/3 — REVISE  ({len(agents_list)} agents in parallel)")
    phase3_start = time.time()
    completed_p3 = [0]

    def _revise_one(agent_name: str) -> tuple:
        t = time.time()
        agent = crewai_agents[agent_name]
        relevant = {k: v for k, v in reviews.items() if k.endswith(f"__{agent_name}")}
        reviews_text = "\n\n".join(
            f"### Review from {k.split('__reviews__')[0]}:\n{v}"
            for k, v in relevant.items()
        ) or "(no reviews available)"
        task = Task(
            description=(
                f"Revise your original draft based on these peer reviews:\n\n"
                f"Original Draft:\n{drafts[agent_name]}\n\n"
                f"Peer Reviews:\n{reviews_text}\n\n"
                f"Produce a revised analysis incorporating valid critique."
            ),
            agent=agent,
            expected_output="Revised structured markdown analysis.",
        )
        text = _run_task(agent, task)
        completed_p3[0] += 1
        _info(
            f"  ✓ [{completed_p3[0]}/{len(agents_list)}] revision done: {agent_name} ({time.time()-t:.1f}s)"
            f"  — {len(agents_list) - completed_p3[0]} left"
        )
        return agent_name, text

    with ThreadPoolExecutor(max_workers=len(agents_list)) as pool:
        futures_p3 = {pool.submit(_revise_one, name): name for name in agents_list}
        _info(f"  → submitted {len(agents_list)} revision tasks, waiting…")
        revisions = {}
        for fut in as_completed(futures_p3):
            name, text = fut.result()
            revisions[name] = text

    _info(f"Phase 3 done in {time.time()-phase3_start:.1f}s")
    _info("all phases complete — writing output")

    return {
        "drafts": drafts,
        "reviews": reviews,
        "revisions": revisions,
        "token_usage": {"total": 0, "by_phase": {}},
    }


def main():
    parser = argparse.ArgumentParser(description="roadmapai CrewAI agent runner")
    parser.add_argument("--input-json", required=True, help="Path to input JSON payload")
    parser.add_argument("--output-json", required=True, help="Path to write output JSON")
    args = parser.parse_args()

    with open(args.input_json) as f:
        payload = json.load(f)

    run_id = payload["run_id"]
    api_key = os.environ.get("OPENAI_API_KEY", "")

    try:
        if not api_key:
            result = mock_output(payload["agents"])
        else:
            result = run_crewai(payload)

        output = {
            "run_id": run_id,
            "status": "success",
            **result,
        }
    except Exception as e:
        output = {
            "run_id": run_id,
            "status": "error",
            "error": str(e),
            "drafts": {},
            "reviews": {},
            "revisions": {},
            "token_usage": {"total": 0, "by_phase": {}},
        }
        tmp = args.output_json + ".tmp"
        with open(tmp, "w") as f:
            json.dump(output, f, indent=2)
        os.replace(tmp, args.output_json)
        sys.exit(1)

    tmp = args.output_json + ".tmp"
    with open(tmp, "w") as f:
        json.dump(output, f, indent=2)
    os.replace(tmp, args.output_json)


if __name__ == "__main__":
    main()
