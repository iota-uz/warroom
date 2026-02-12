#!/usr/bin/env python3
"""Curate 50 hard MMLU-Pro questions for War Room eval.

Downloads from HuggingFace (TIGER-Lab/MMLU-Pro), filters to the hardest
categories (engineering, physics, math, chemistry, law), samples 50 questions,
and writes .eval/datasets/mmlu_pro_50.json.

Usage: python .eval/scripts/curate_mmlu_pro.py
"""

import json
import os
import random
import string

from datasets import load_dataset

# Categories where cheap models score lowest (35-55%) and reasoning helps most.
HARD_CATEGORIES = {"engineering", "physics", "math", "chemistry", "law"}


def build_choices(options: list[str]) -> dict[str, str]:
    """Convert options list to letter-keyed choices dict (A-J)."""
    choices = {}
    for i, opt in enumerate(options):
        if i >= 10:
            break
        letter = string.ascii_uppercase[i]
        choices[letter] = opt
    return choices


def main():
    random.seed(42)

    print("Loading MMLU-Pro test split from HuggingFace...")
    ds = load_dataset("TIGER-Lab/MMLU-Pro", split="test")
    print(f"Loaded {len(ds)} examples")

    # Filter to hard categories
    hard = [ex for ex in ds if ex["category"] in HARD_CATEGORIES]
    print(f"Filtered to {len(hard)} hard-category questions ({', '.join(sorted(HARD_CATEGORIES))})")

    # Sample 50 questions
    random.shuffle(hard)
    selected = hard[: min(50, len(hard))]

    questions = []
    for i, item in enumerate(selected):
        choices = build_choices(item["options"])
        ground_truth = item["answer"]

        if not choices or not ground_truth:
            print(f"  Warning: skipping item — couldn't parse choices/answer")
            continue

        questions.append(
            {
                "id": i,
                "question": item["question"],
                "choices": choices,
                "ground_truth": ground_truth,
                "category": item["category"],
            }
        )

    # Write output
    out_dir = os.path.join(os.path.dirname(__file__), "..", "datasets")
    os.makedirs(out_dir, exist_ok=True)
    out_path = os.path.join(out_dir, "mmlu_pro_50.json")

    with open(out_path, "w") as f:
        json.dump(questions, f, indent=2)

    print(f"Wrote {len(questions)} questions to {out_path}")

    # Print category distribution
    cats = {}
    for q in questions:
        cats[q["category"]] = cats.get(q["category"], 0) + 1
    for cat in sorted(cats):
        print(f"  {cat}: {cats[cat]}")

    # Print a few samples
    for q in questions[:3]:
        print(
            f"  [{q['id']}] ({q['category']}) {q['question'][:80]}... -> {q['ground_truth']}"
        )


if __name__ == "__main__":
    main()
