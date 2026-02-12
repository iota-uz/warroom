#!/usr/bin/env python3
"""Curate 50 GPQA Diamond questions for War Room eval.

Downloads from HuggingFace (public mirror with MC format),
extracts multiple-choice options and correct answer letter,
and writes .eval/datasets/gpqa_diamond_50.json.

Usage: python .eval/scripts/curate_gpqa.py
"""

import json
import os
import random
import re

from datasets import load_dataset


def extract_choices(problem: str) -> tuple[str, dict[str, str]]:
    """Extract question text and choices from the MC problem format.

    The problem format embeds choices like:
        (A) first option
        (B) second option
        ...
    """
    # Split at the first choice marker
    match = re.search(r"\n\s*\(A\)\s", problem)
    if not match:
        return problem.strip(), {}

    question_text = problem[: match.start()].strip()
    choices_text = problem[match.start() :].strip()

    # Remove trailing instruction line (e.g. "Please write your final answer...")
    choices_text = re.sub(
        r"\n\s*Please write your final answer.*$", "", choices_text, flags=re.DOTALL
    ).strip()

    choices = {}
    for m in re.finditer(
        r"\(([A-D])\)\s*(.*?)(?=\n\s*\([A-D]\)|$)", choices_text, re.DOTALL
    ):
        letter = m.group(1)
        text = m.group(2).strip()
        choices[letter] = text

    return question_text, choices


def extract_answer_letter(solution: str) -> str:
    """Extract the letter from \\boxed{X} format."""
    match = re.search(r"\\boxed\{([A-D])\}", solution)
    if match:
        return match.group(1)
    # Fallback: just look for a single capital letter
    match = re.search(r"[A-D]", solution)
    return match.group(0) if match else ""


def main():
    random.seed(42)

    print("Loading GPQA Diamond (MC) from HuggingFace...")
    ds = load_dataset("hendrydong/gpqa_diamond_mc", split="test")
    print(f"Loaded {len(ds)} examples")

    # Sample 50 questions
    indices = list(range(len(ds)))
    random.shuffle(indices)
    selected = sorted(indices[: min(50, len(indices))])

    questions = []
    for i, idx in enumerate(selected):
        item = ds[idx]

        question_text, choices = extract_choices(item["problem"])
        ground_truth = extract_answer_letter(item["solution"])

        if not choices or not ground_truth:
            print(f"  Warning: skipping item {idx} — couldn't parse choices/answer")
            continue

        questions.append(
            {
                "id": i,
                "question": question_text,
                "choices": choices,
                "ground_truth": ground_truth,
            }
        )

    # Write output
    out_dir = os.path.join(os.path.dirname(__file__), "..", "datasets")
    os.makedirs(out_dir, exist_ok=True)
    out_path = os.path.join(out_dir, "gpqa_diamond_50.json")

    with open(out_path, "w") as f:
        json.dump(questions, f, indent=2)

    print(f"Wrote {len(questions)} questions to {out_path}")
    for q in questions[:3]:
        print(
            f"  [{q['id']}] {q['question'][:80]}... → {q['ground_truth']}"
        )


if __name__ == "__main__":
    main()
