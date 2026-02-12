#!/usr/bin/env python3
"""Curate 50 GSM8K questions for War Room eval.

Downloads from HuggingFace, extracts ground-truth numeric answers,
and writes .eval/datasets/gsm8k_50.json.

Usage: python .eval/scripts/curate_gsm8k.py
"""

import json
import os
import re
import random

from datasets import load_dataset


def extract_answer(answer_text: str) -> str:
    """Extract the numeric answer from GSM8K's '#### <number>' format."""
    match = re.search(r"####\s*(.+)", answer_text)
    if match:
        # Remove commas from numbers like 1,234
        return match.group(1).strip().replace(",", "")
    return answer_text.strip()


def main():
    random.seed(42)

    print("Loading GSM8K test set from HuggingFace...")
    ds = load_dataset("openai/gsm8k", "main", split="test")

    # Sample 50 questions with diverse difficulty
    indices = list(range(len(ds)))
    random.shuffle(indices)
    selected = sorted(indices[:50])

    questions = []
    for i, idx in enumerate(selected):
        item = ds[idx]
        questions.append({
            "id": i,
            "question": item["question"],
            "ground_truth": extract_answer(item["answer"]),
        })

    # Write output
    out_dir = os.path.join(os.path.dirname(__file__), "..", "datasets")
    os.makedirs(out_dir, exist_ok=True)
    out_path = os.path.join(out_dir, "gsm8k_50.json")

    with open(out_path, "w") as f:
        json.dump(questions, f, indent=2)

    print(f"Wrote {len(questions)} questions to {out_path}")
    # Print a few samples
    for q in questions[:3]:
        print(f"  [{q['id']}] {q['question'][:80]}... → {q['ground_truth']}")


if __name__ == "__main__":
    main()
