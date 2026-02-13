#!/usr/bin/env python3
"""Score War Room eval results.

Reads a results JSON file, scores each question against ground truth,
updates the JSON with `correct` field and aggregate accuracy.

Usage: python .eval/scoring/score.py .eval/results/<run>.json

Scoring routes by question type (inferred from presence of choices):
  - Multiple-choice: letter exact match (case-insensitive)
  - Open-ended: sympy.simplify comparison with numeric/string fallback
"""

import json
import re
import sys
from collections import defaultdict
from pathlib import Path


def score_mc(predicted: str, ground_truth: str) -> bool:
    """Letter exact match (case-insensitive)."""
    return predicted.strip().upper() == ground_truth.strip().upper()


def score_open(predicted: str, ground_truth: str) -> bool:
    """Math scoring: try sympy simplification, fall back to string/numeric."""
    predicted = clean_latex(predicted)
    ground_truth = clean_latex(ground_truth)

    # Try exact string match first
    if predicted.strip() == ground_truth.strip():
        return True

    # Try numeric comparison
    try:
        pred_num = float(predicted.replace(",", ""))
        gt_num = float(ground_truth.replace(",", ""))
        if abs(pred_num - gt_num) < 1e-6:
            return True
    except (ValueError, TypeError):
        pass

    # Try sympy
    try:
        from sympy import simplify, sympify
        from sympy.parsing.latex import parse_latex

        try:
            pred_expr = parse_latex(predicted)
        except Exception:
            pred_expr = sympify(predicted)

        try:
            gt_expr = parse_latex(ground_truth)
        except Exception:
            gt_expr = sympify(ground_truth)

        diff = simplify(pred_expr - gt_expr)
        return diff == 0
    except Exception:
        pass

    return False


def clean_latex(s: str) -> str:
    """Remove common LaTeX formatting."""
    s = s.strip()
    s = re.sub(r"\\text\{([^}]*)\}", r"\1", s)
    s = s.strip("$")
    s = s.replace("\\left", "").replace("\\right", "")
    return s.strip()


def is_multiple_choice(q: dict) -> bool:
    """Check if a question is multiple-choice (has choices)."""
    choices = q.get("choices")
    return isinstance(choices, dict) and len(choices) > 0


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

    correct = 0
    total = 0
    errors = 0

    # Per-source tracking
    source_stats = defaultdict(lambda: {"correct": 0, "total": 0, "errors": 0})

    for q in run["questions"]:
        source = q.get("source", "unknown")

        if q.get("error"):
            errors += 1
            source_stats[source]["errors"] += 1
            q["correct"] = None
            continue

        predicted = q.get("predicted_answer", "")
        ground_truth = q.get("ground_truth", "")

        if not predicted:
            q["correct"] = False
            total += 1
            source_stats[source]["total"] += 1
            continue

        # Route scoring by question type
        if is_multiple_choice(q):
            is_correct = score_mc(predicted, ground_truth)
        else:
            is_correct = score_open(predicted, ground_truth)

        q["correct"] = is_correct
        total += 1
        source_stats[source]["total"] += 1
        if is_correct:
            correct += 1
            source_stats[source]["correct"] += 1

    accuracy = correct / max(total, 1)
    run["accuracy"] = accuracy

    # Write updated results back
    with open(results_path, "w") as f:
        json.dump(run, f, indent=2)

    # Print summary
    print(f"\n{'='*50}")
    print(f"Benchmark: {run.get('benchmark', 'warroom')}")
    print(f"{'='*50}")
    print(f"Total questions: {len(run['questions'])}")
    print(f"Completed:       {total}")
    print(f"Errors:          {errors}")
    print(f"Correct:         {correct}/{total}")
    print(f"Accuracy:        {accuracy:.1%}")
    print(f"Total cost:      ${run.get('total_cost_usd', 0):.4f}")
    print(f"{'='*50}")

    # Per-source breakdown
    if source_stats:
        print(f"\nPer-source accuracy:")
        for source in sorted(source_stats):
            s = source_stats[source]
            src_total = s["total"]
            src_correct = s["correct"]
            src_acc = src_correct / max(src_total, 1)
            print(f"  {source:12s}  {src_correct}/{src_total} ({src_acc:.0%})")

    # Per-question details
    print(f"\nPer-question breakdown:")
    for q in run["questions"]:
        status = "ERROR" if q.get("error") else ("CORRECT" if q.get("correct") else "WRONG")
        predicted = q.get("predicted_answer", "N/A")
        gt = q.get("ground_truth", "")
        source = q.get("source", "")
        print(f"  [{q['id']:3d}] {status:8s}  predicted={predicted:<15s}  ground_truth={gt:<15s}  source={source}")

    print(f"\nResults updated in: {results_path}")


if __name__ == "__main__":
    main()
