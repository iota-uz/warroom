#!/usr/bin/env python3
"""Curate 40 MATH Level 5 questions for War Room eval.

Downloads from HuggingFace, filters to Level 5 (hardest),
extracts ground-truth answers, and writes .eval/datasets/math_level5_40.json.

Usage: python .eval/scripts/curate_math.py
"""

import json
import os
import re
import random

from datasets import load_dataset


def extract_boxed(text: str) -> str:
    """Extract the content of \\boxed{...} from a LaTeX solution."""
    # Handle nested braces
    match = re.search(r"\\boxed\{", text)
    if not match:
        return text.strip()

    start = match.end()
    depth = 1
    pos = start
    while pos < len(text) and depth > 0:
        if text[pos] == "{":
            depth += 1
        elif text[pos] == "}":
            depth -= 1
        pos += 1

    return text[start : pos - 1].strip()


def main():
    random.seed(42)

    print("Loading MATH dataset from HuggingFace (EleutherAI mirror)...")
    subsets = [
        "algebra", "counting_and_probability", "geometry",
        "intermediate_algebra", "number_theory", "prealgebra", "precalculus",
    ]
    all_ds = []
    for s in subsets:
        all_ds.append(load_dataset("EleutherAI/hendrycks_math", s, split="test"))
    from datasets import concatenate_datasets
    ds = concatenate_datasets(all_ds)

    # Filter to Level 5 only
    level5 = [i for i in range(len(ds)) if ds[i].get("level") == "Level 5"]
    print(f"Found {len(level5)} Level 5 problems out of {len(ds)} total")

    # Sample 40 questions
    random.shuffle(level5)
    selected = sorted(level5[:min(40, len(level5))])

    questions = []
    for i, idx in enumerate(selected):
        item = ds[idx]
        answer = extract_boxed(item["solution"])

        questions.append({
            "id": i,
            "question": item["problem"],
            "ground_truth": answer,
        })

    # Write output
    out_dir = os.path.join(os.path.dirname(__file__), "..", "datasets")
    os.makedirs(out_dir, exist_ok=True)
    out_path = os.path.join(out_dir, "math_level5_40.json")

    with open(out_path, "w") as f:
        json.dump(questions, f, indent=2)

    print(f"Wrote {len(questions)} questions to {out_path}")
    for q in questions[:3]:
        print(f"  [{q['id']}] {q['question'][:80]}... → {q['ground_truth']}")


if __name__ == "__main__":
    main()
