#!/usr/bin/env python3
"""Curate the unified warroom benchmark dataset.

Selects 15 extremely hard questions from 3 sources, specifically chosen
to test whether a 6-model council debate improves over any single model.

Sources:
  - GPQA Diamond: 5 PhD-level science questions (physics, chemistry)
  - MATH Level 5: 5 competition-hard math (intermediate algebra, precalculus, number theory)
  - MMLU-Pro:     5 lowest-accuracy categories (physics, engineering, chemistry)

Output: .eval/datasets/warroom.json

Usage: python .eval/scripts/curate_warroom.py
"""

import json
import os
import random
import re
import string

from datasets import load_dataset, concatenate_datasets

SEED = 42


# ---------------------------------------------------------------------------
# GPQA Diamond — 5 hardest PhD-level science questions
# ---------------------------------------------------------------------------

def curate_gpqa(rng: random.Random) -> list[dict]:
    """Sample 5 questions from GPQA Diamond (MC format)."""
    print("Loading GPQA Diamond (MC) from HuggingFace...")
    ds = load_dataset("hendrydong/gpqa_diamond_mc", split="test")
    print(f"  Loaded {len(ds)} examples")

    indices = list(range(len(ds)))
    rng.shuffle(indices)
    selected = indices[:5]

    questions = []
    for idx in selected:
        item = ds[idx]
        question_text, choices = _extract_gpqa_choices(item["problem"])
        ground_truth = _extract_gpqa_answer(item["solution"])
        if not choices or not ground_truth:
            continue
        questions.append({
            "question": question_text,
            "choices": choices,
            "ground_truth": ground_truth,
            "source": "gpqa",
            "category": "science",
        })
    return questions


def _extract_gpqa_choices(problem: str) -> tuple[str, dict[str, str]]:
    match = re.search(r"\n\s*\(A\)\s", problem)
    if not match:
        return problem.strip(), {}
    question_text = problem[:match.start()].strip()
    choices_text = problem[match.start():].strip()
    choices_text = re.sub(
        r"\n\s*Please write your final answer.*$", "", choices_text, flags=re.DOTALL
    ).strip()
    choices = {}
    for m in re.finditer(r"\(([A-D])\)\s*(.*?)(?=\n\s*\([A-D]\)|$)", choices_text, re.DOTALL):
        choices[m.group(1)] = m.group(2).strip()
    return question_text, choices


def _extract_gpqa_answer(solution: str) -> str:
    match = re.search(r"\\boxed\{([A-D])\}", solution)
    if match:
        return match.group(1)
    match = re.search(r"[A-D]", solution)
    return match.group(0) if match else ""


# ---------------------------------------------------------------------------
# MATH Level 5 — 5 hardest subtopics
# ---------------------------------------------------------------------------

HARD_MATH_SUBTOPICS = {"intermediate_algebra", "precalculus", "number_theory"}


def curate_math(rng: random.Random) -> list[dict]:
    """Sample 5 Level 5 questions from the hardest MATH subtopics."""
    print("Loading MATH dataset from HuggingFace (EleutherAI mirror)...")
    all_ds = []
    for s in HARD_MATH_SUBTOPICS:
        all_ds.append(load_dataset("EleutherAI/hendrycks_math", s, split="test"))
    ds = concatenate_datasets(all_ds)

    # Filter to Level 5 only
    level5 = [i for i in range(len(ds)) if ds[i].get("level") == "Level 5"]
    print(f"  Found {len(level5)} Level 5 problems in {', '.join(sorted(HARD_MATH_SUBTOPICS))}")

    rng.shuffle(level5)
    selected = level5[:5]

    questions = []
    for idx in selected:
        item = ds[idx]
        answer = _extract_boxed(item["solution"])
        questions.append({
            "question": item["problem"],
            "ground_truth": answer,
            "source": "math",
            "category": item.get("type", "math"),
        })
    return questions


def _extract_boxed(text: str) -> str:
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
    return text[start:pos - 1].strip()


# ---------------------------------------------------------------------------
# MMLU-Pro — 5 lowest-accuracy categories
# ---------------------------------------------------------------------------

HARD_MMLU_CATEGORIES = {"physics", "engineering", "chemistry"}


def curate_mmlu_pro(rng: random.Random) -> list[dict]:
    """Sample 5 questions from the hardest MMLU-Pro categories."""
    print("Loading MMLU-Pro test split from HuggingFace...")
    ds = load_dataset("TIGER-Lab/MMLU-Pro", split="test")
    print(f"  Loaded {len(ds)} examples")

    hard = [ex for ex in ds if ex["category"] in HARD_MMLU_CATEGORIES]
    print(f"  Filtered to {len(hard)} hard-category questions ({', '.join(sorted(HARD_MMLU_CATEGORIES))})")

    rng.shuffle(hard)
    selected = hard[:5]

    questions = []
    for item in selected:
        choices = {}
        for i, opt in enumerate(item["options"]):
            if i >= 10:
                break
            choices[string.ascii_uppercase[i]] = opt
        ground_truth = item["answer"]
        if not choices or not ground_truth:
            continue
        questions.append({
            "question": item["question"],
            "choices": choices,
            "ground_truth": ground_truth,
            "source": "mmlu_pro",
            "category": item["category"],
        })
    return questions


# ---------------------------------------------------------------------------
# Main
# ---------------------------------------------------------------------------

def main():
    rng = random.Random(SEED)

    gpqa = curate_gpqa(rng)
    math_qs = curate_math(rng)
    mmlu = curate_mmlu_pro(rng)

    # Combine and assign sequential IDs
    all_questions = gpqa + math_qs + mmlu
    for i, q in enumerate(all_questions):
        q["id"] = i

    # Write output
    out_dir = os.path.join(os.path.dirname(__file__), "..", "datasets")
    os.makedirs(out_dir, exist_ok=True)
    out_path = os.path.join(out_dir, "warroom.json")

    with open(out_path, "w") as f:
        json.dump(all_questions, f, indent=2)

    print(f"\nWrote {len(all_questions)} questions to {out_path}")

    # Summary
    sources = {}
    for q in all_questions:
        src = q["source"]
        sources[src] = sources.get(src, 0) + 1
    print("\nBreakdown:")
    for src in sorted(sources):
        mc = sum(1 for q in all_questions if q["source"] == src and "choices" in q)
        oe = sources[src] - mc
        print(f"  {src:12s}: {sources[src]} questions ({mc} MC, {oe} open-ended)")

    print("\nSample questions:")
    for q in all_questions[:3]:
        qtype = "MC" if "choices" in q else "open"
        print(f"  [{q['id']}] ({q['source']}/{qtype}) {q['question'][:80]}... → {q['ground_truth']}")


if __name__ == "__main__":
    main()
