#!/usr/bin/env python3
"""Score War Room eval results (decision-based benchmark).

Reads a results JSON file produced by `go run ./cmd/eval` and prints
a detailed summary of judge scores, baseline comparisons, and trap accuracy.

Usage: python .eval/scoring/score.py .eval/results/<run>.json
"""

import json
import sys
from collections import defaultdict
from pathlib import Path


def main():
    if len(sys.argv) < 2:
        print("Usage: python score.py <results.json>")
        sys.exit(1)

    results_path = Path(sys.argv[1])
    if not results_path.exists():
        print(f"File not found: {results_path}")
        sys.exit(1)

    with open(results_path) as f:
        run = json.load(f)

    scenarios = run.get("scenarios", [])
    metrics = run.get("metrics")
    mode = run.get("mode", "unknown")

    print(f"\n{'=' * 60}")
    print(f"Benchmark: {run.get('benchmark', 'decisions')}")
    print(f"Mode:      {mode}")
    print(f"Scenarios: {len(scenarios)}")
    print(f"Cost:      ${run.get('total_cost_usd', 0):.4f}")
    print(f"{'=' * 60}")

    # Headline metrics
    if metrics:
        print(f"\n--- Headline Metrics ---")
        print(f"  Debate score:       {metrics.get('debate_score', 0):.2f}")
        print(f"  Single score:       {metrics.get('single_score', 0):.2f}")
        print(f"  Voting score:       {metrics.get('voting_score', 0):.2f}")

        dvv = metrics.get("debate_vs_voting", 0)
        dvs = metrics.get("debate_vs_single", 0)
        print(f"  Debate vs Voting:   {dvv:+.2f} {'✓' if dvv > 0 else '✗'}")
        print(f"  Debate vs Single:   {dvs:+.2f} {'✓' if dvs > 0 else '✗'}")

        dta = metrics.get("debate_trap_accuracy", 0)
        sta = metrics.get("single_trap_accuracy", 0)
        vta = metrics.get("voting_trap_accuracy", 0)
        print(f"  Trap accuracy:      debate={dta:.0%}  single={sta:.0%}  voting={vta:.0%}")

        ce = metrics.get("cost_efficiency", 0)
        print(f"  Cost efficiency:    {ce:.2f} score/$ (debate)")

        kappa = metrics.get("inter_judge_kappa", 0)
        kappa_label = (
            "excellent" if kappa > 0.8 else
            "good" if kappa > 0.6 else
            "moderate" if kappa > 0.4 else
            "fair" if kappa > 0.2 else
            "poor"
        )
        print(f"  Inter-judge kappa:  {kappa:.2f} ({kappa_label})")

    # Per-category breakdown
    category_scores = defaultdict(lambda: {"debate": [], "single": [], "voting": []})
    for s in scenarios:
        cat = s.get("category", "unknown")
        for mode_key in ["debate", "single", "voting"]:
            judge = s.get(f"{mode_key}_judge")
            if judge and "total" in judge:
                category_scores[cat][mode_key].append(judge["total"])

    if category_scores:
        print(f"\n--- Per-Category Scores ---")
        print(f"  {'Category':<22s} {'Debate':>7s} {'Single':>7s} {'Voting':>7s}")
        print(f"  {'-' * 22} {'-' * 7} {'-' * 7} {'-' * 7}")
        for cat in sorted(category_scores):
            scores = category_scores[cat]
            d = _mean(scores["debate"])
            s = _mean(scores["single"])
            v = _mean(scores["voting"])
            print(f"  {cat:<22s} {d:>7.2f} {s:>7.2f} {v:>7.2f}")

    # Per-scenario details
    print(f"\n--- Per-Scenario Breakdown ---")
    print(f"  {'ID':>3s}  {'Title':<40s}  {'Cat':<16s}  {'Debate':>7s}  {'Single':>7s}  {'Voting':>7s}  {'Trap':>5s}")
    print(f"  {'---':>3s}  {'-' * 40}  {'-' * 16}  {'-' * 7}  {'-' * 7}  {'-' * 7}  {'-' * 5}")
    for s in scenarios:
        sid = s.get("id", -1)
        title = s.get("title", "")[:40]
        cat = s.get("category", "")[:16]
        d_score = _judge_total(s.get("debate_judge"))
        s_score = _judge_total(s.get("single_judge"))
        v_score = _judge_total(s.get("voting_judge"))
        trap = _trap_summary(s)
        error = s.get("error", "")
        if error:
            print(f"  {sid:>3d}  {title:<40s}  {cat:<16s}  {'ERROR':>7s}  {'':>7s}  {'':>7s}  {trap:>5s}")
        else:
            print(f"  {sid:>3d}  {title:<40s}  {cat:<16s}  {d_score:>7s}  {s_score:>7s}  {v_score:>7s}  {trap:>5s}")

    # Dimension breakdown (averaged across all scenarios)
    if any(s.get("debate_judge") for s in scenarios):
        print(f"\n--- Dimension Breakdown (Debate) ---")
        dims = ["tradeoff_identification", "risk_coverage", "evidence_quality",
                "actionability", "intellectual_honesty"]
        dim_labels = ["Tradeoff ID", "Risk Coverage", "Evidence Quality",
                      "Actionability", "Intellectual Honesty"]
        weights = [0.25, 0.25, 0.20, 0.15, 0.15]
        for dim, label, w in zip(dims, dim_labels, weights):
            vals = [s["debate_judge"][dim] for s in scenarios
                    if s.get("debate_judge") and dim in s["debate_judge"]]
            if vals:
                avg = sum(vals) / len(vals)
                print(f"  {label:<22s}  {avg:.2f}  (weight: {w:.0%})")

    print(f"\nResults file: {results_path}")


def _mean(vals: list) -> float:
    return sum(vals) / len(vals) if vals else 0.0


def _judge_total(judge: dict | None) -> str:
    if judge is None:
        return "—"
    return f"{judge.get('total', 0):.2f}"


def _trap_summary(scenario: dict) -> str:
    """Summarize trap results across modes (D=debate, S=single, V=voting)."""
    parts = []
    for prefix, label in [("debate", "D"), ("single", "S"), ("voting", "V")]:
        val = scenario.get(f"{prefix}_trap_avoided")
        if val is True:
            parts.append(f"{label}✓")
        elif val is False:
            parts.append(f"{label}✗")
    return " ".join(parts) if parts else ""


if __name__ == "__main__":
    main()
