#!/usr/bin/env python3
"""Score War Room eval results.

Reads a results JSON file, scores each question against ground truth,
updates the JSON with `correct` field and aggregate accuracy.

Usage: python .eval/scoring/score.py .eval/results/<run>.json

Scoring rules:
  - GSM8K: numeric match with 1e-6 tolerance
  - GPQA: letter exact match (case-insensitive)
  - MATH: sympy.simplify comparison with numeric/string fallback
"""

import json
import re
import sys
from pathlib import Path


def score_gsm8k(predicted: str, ground_truth: str) -> bool:
    """Numeric match with tolerance."""
    try:
        pred = float(predicted.replace(",", ""))
        gt = float(ground_truth.replace(",", ""))
        return abs(pred - gt) < 1e-6
    except (ValueError, TypeError):
        return predicted.strip() == ground_truth.strip()


def score_gpqa(predicted: str, ground_truth: str) -> bool:
    """Letter exact match (case-insensitive)."""
    return predicted.strip().upper() == ground_truth.strip().upper()


def score_math(predicted: str, ground_truth: str) -> bool:
    """Math scoring: try sympy simplification, fall back to string/numeric."""
    # Clean up LaTeX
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
    # Remove \text{...}
    s = re.sub(r"\\text\{([^}]*)\}", r"\1", s)
    # Remove $ delimiters
    s = s.strip("$")
    # Remove \left and \right
    s = s.replace("\\left", "").replace("\\right", "")
    return s.strip()


SCORERS = {
    "gsm8k": score_gsm8k,
    "gpqa": score_gpqa,
    "math": score_math,
}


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

    benchmark = run["benchmark"]
    scorer = SCORERS.get(benchmark)
    if scorer is None:
        print(f"Unknown benchmark: {benchmark}")
        print(f"Supported: {', '.join(SCORERS.keys())}")
        sys.exit(1)

    correct = 0
    total = 0
    errors = 0

    for q in run["questions"]:
        if q.get("error"):
            errors += 1
            q["correct"] = None
            continue

        predicted = q.get("predicted_answer", "")
        ground_truth = q.get("ground_truth", "")

        if not predicted:
            q["correct"] = False
            total += 1
            continue

        is_correct = scorer(predicted, ground_truth)
        q["correct"] = is_correct
        total += 1
        if is_correct:
            correct += 1

    accuracy = correct / max(total, 1)
    run["accuracy"] = accuracy

    # Write updated results back
    with open(results_path, "w") as f:
        json.dump(run, f, indent=2)

    # Print summary
    print(f"\n{'='*50}")
    print(f"Benchmark: {benchmark}")
    print(f"{'='*50}")
    print(f"Total questions: {len(run['questions'])}")
    print(f"Completed:       {total}")
    print(f"Errors:          {errors}")
    print(f"Correct:         {correct}/{total}")
    print(f"Accuracy:        {accuracy:.1%}")
    print(f"Total cost:      ${run.get('total_cost_usd', 0):.4f}")
    print(f"{'='*50}")

    # Print per-question details
    print(f"\nPer-question breakdown:")
    for q in run["questions"]:
        status = "ERROR" if q.get("error") else ("CORRECT" if q.get("correct") else "WRONG")
        predicted = q.get("predicted_answer", "N/A")
        gt = q.get("ground_truth", "")
        print(f"  [{q['id']:3d}] {status:8s}  predicted={predicted:<15s}  ground_truth={gt}")

    print(f"\nResults updated in: {results_path}")


if __name__ == "__main__":
    main()
