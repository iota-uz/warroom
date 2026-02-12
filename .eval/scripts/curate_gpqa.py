#!/usr/bin/env python3
"""Curate 50 GPQA Diamond questions for War Room eval.

Downloads from HuggingFace (may require HF_TOKEN for gated dataset),
extracts multiple-choice options and correct answer letter,
and writes .eval/datasets/gpqa_diamond_50.json.

Usage: python .eval/scripts/curate_gpqa.py
       HF_TOKEN=hf_xxx python .eval/scripts/curate_gpqa.py  # if gated

Note: GPQA Diamond is a gated dataset. You may need to:
1. Accept the terms at https://huggingface.co/datasets/Idavidrein/gpqa
2. Set HF_TOKEN environment variable with your token
"""

import json
import os
import random

from datasets import load_dataset


def main():
    random.seed(42)

    token = os.environ.get("HF_TOKEN")

    print("Loading GPQA Diamond from HuggingFace...")
    try:
        ds = load_dataset("Idavidrein/gpqa", "gpqa_diamond", split="train", token=token)
    except Exception as e:
        print(f"Error loading GPQA: {e}")
        print("GPQA Diamond may require authentication. Set HF_TOKEN env var.")
        print("See: https://huggingface.co/datasets/Idavidrein/gpqa")
        return

    # Sample 50 questions
    indices = list(range(len(ds)))
    random.shuffle(indices)
    selected = sorted(indices[:min(50, len(indices))])

    questions = []
    for i, idx in enumerate(selected):
        item = ds[idx]

        # GPQA has columns: Question, Correct Answer, Incorrect Answer 1/2/3
        choices = {
            "A": item.get("Correct Answer", ""),
            "B": item.get("Incorrect Answer 1", ""),
            "C": item.get("Incorrect Answer 2", ""),
            "D": item.get("Incorrect Answer 3", ""),
        }

        # Shuffle choices so correct answer isn't always A
        letters = list(choices.keys())
        values = list(choices.values())
        combined = list(zip(letters, values))
        random.shuffle(combined)

        shuffled_choices = {}
        correct_letter = "A"
        for j, (_, val) in enumerate(combined):
            letter = chr(65 + j)  # A, B, C, D
            shuffled_choices[letter] = val
            if val == item.get("Correct Answer", ""):
                correct_letter = letter

        questions.append({
            "id": i,
            "question": item["Question"],
            "choices": shuffled_choices,
            "ground_truth": correct_letter,
        })

    # Write output
    out_dir = os.path.join(os.path.dirname(__file__), "..", "datasets")
    os.makedirs(out_dir, exist_ok=True)
    out_path = os.path.join(out_dir, "gpqa_diamond_50.json")

    with open(out_path, "w") as f:
        json.dump(questions, f, indent=2)

    print(f"Wrote {len(questions)} questions to {out_path}")
    for q in questions[:3]:
        print(f"  [{q['id']}] {q['question'][:80]}... → {q['ground_truth']}")


if __name__ == "__main__":
    main()
