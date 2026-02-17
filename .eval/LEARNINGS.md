# Eval Framework: Learnings & Open Problems

## The Core Problem

Our trap scenarios (IDs 0-4) are too easy. Even cheap models (GPT-4o-mini, Haiku, Flash) score 4.85/5.0 with 100% trap accuracy. The benchmark doesn't discriminate between cheap and expensive models, which means it can't measure whether debate adds value.

### Why Traps Fail

The scenario text embeds all counter-evidence directly. The model doesn't need domain expertise or multi-step reasoning — it just needs to read carefully. Example: our SaaS growth trap literally says "Month-1 retention declining: 68% → 54% → 41%" and "excluding that cluster, cross-org usage is 6%." Any model spots this.

We tried two iterations:
1. **v1**: Textbook statistical fallacies (base rate neglect, Simpson's paradox) — LLMs have seen these thousands of times in training data.
2. **v2**: Domain-specific traps (network effects misidentification, cloud TCO bias, pharma evergreening, hub-and-spoke economics, AV safety statistics) — still too easy because the counter-evidence is spelled out in the scenario text.

### The Deeper Problem: Binary Traps Are the Wrong Abstraction

Real strategic decisions almost never have a single correct answer. They have tradeoffs, context-dependent optima, and defensible disagreements. Binary "avoided the trap or not" tests one narrow thing (careful reading), not the quality of reasoning.

This matters because **debate should shine on genuinely ambiguous problems** — surfacing tensions between legitimate positions that a single model would gloss over. If the eval only tests "did you spot the trick," we're measuring the wrong thing.

## The LLM-as-Judge Calibration Problem

If there's no ground truth (multiple defensible answers), how does a judge model distinguish "genuinely deeper analysis" from "longer, more confident-sounding text"?

Research shows LLM judges exhibit overconfidence bias and prefer verbose, well-structured responses regardless of actual reasoning quality. Cheap models that produce long, authoritative text score well even when reasoning is shallow.

### Approaches That Work

1. **Ground the judge with specific checklists** — Instead of "rate reasoning quality 1-5," give the judge a list of specific insights/tradeoffs/risks that should appear. Turns subjective quality into objective coverage.
2. **Adversarial judges** — One judge scores quality, another tries to find flaws. Flaw-finding is better calibrated than quality-rating.
3. **Pairwise comparison > absolute scoring** — "Which analysis is more thorough?" is easier for models than "rate this 1-5."
4. **Human-verifiable ground truth in ambiguous scenarios** — No single right answer, but specific tensions/risks that MUST be identified. Score on coverage of "key insights," not on which option is chosen.

**Our proposed approach**: Option 4. Each scenario has a hidden checklist of "key insights" — facts, tensions, risks, second-order effects that any good analysis must surface, regardless of which direction it recommends. The judge checks coverage, not correctness.

## Key Research Findings

### Hardest Existing Benchmarks

| Benchmark | Frontier Score | Why Hard |
|---|---|---|
| FrontierMath | <2% | Original research-grade math; verifiable answers requiring hours of expert reasoning |
| Humanity's Last Exam | 8.8% | 2,500 questions at the frontier of human knowledge across 100+ disciplines |
| ARC-AGI-2 | 24% | Adversarial abstraction tasks; must discover rules from examples |
| LiveBench | <65% | Monthly refresh from recent sources; no training contamination possible |

### Most Relevant to Our Problem

**"Can LLM Agents Really Debate?"** (2025) — Simple majority voting accounts for most observed gains from multi-agent debate. Debate structure often doesn't add value beyond aggregation. This is the existential question for War Room. Our `debate_vs_voting` metric directly measures this. For debate to genuinely outperform voting, structured rounds need to produce qualitatively different reasoning.
- https://arxiv.org/pdf/2511.07784

**CHBench: Cognitive Hierarchy Benchmark** (2025) — Evaluates strategic reasoning depth using cognitive hierarchy models from behavioral economics. Key finding: the Chat Mechanism (conversational framing) significantly degrades strategic reasoning, while Memory Mechanism enhances it. Warning flag for debate formats.
- https://arxiv.org/abs/2508.11944

**Bias in the Mirror** (ACL 2025) — Two LLM instances engage in self-debate to test position stability. Key measurement: does a model holding the correct position maintain it when confronted with persuasive-but-wrong arguments? Directly relevant to debate robustness.
- https://aclanthology.org/2025.acl-long.106/

**DEBATE Benchmark** (2025) — 36K messages from 2,832 participants. Measures whether debate changes private beliefs vs. social conformity. Distinguishes genuine persuasion from groupthink.
- https://arxiv.org/abs/2510.25110

**SycEval** (AAAI 2025) — Tests sycophantic behavior. Models show significant sycophancy in multi-turn conversations. In debate, this manifests as premature convergence — agreeing with emerging consensus rather than maintaining valid dissent.
- https://arxiv.org/html/2502.08177v2

### Techniques for Making Evals Harder

**Information Omission** — Remove counter-evidence from scenario text. Present only the bullish pitch. Model must identify what's MISSING using domain knowledge. Inspired by consulting case interviews and [AA-Omniscience](https://www.alphaxiv.org/benchmarks/artificial-analysis/aa-omniscience).

**External Knowledge Gates** — Make the flaw invisible without domain knowledge not in the scenario (regulatory constraints, industry base rates, physical limits). Inspired by [Humanity's Last Exam](https://arxiv.org/abs/2501.14249).

**Multi-Step Inference Chains** — Individual data points each look positive, but their COMBINATION reveals the problem. No single smoking gun. From [MMLU-Pro+](https://arxiv.org/abs/2409.02257) and [FineLogic](https://arxiv.org/html/2506.04810v2).

**Adversarial Iterative Filtering (ANLI-style)** — Test each scenario against cheap models. If they score well, remove evidence until they fail. Repeat until cheap < 2/5 but strong > 4/5. From [Adversarial NLI](https://arxiv.org/abs/1910.14599).

**Counterfactual Pairs** — Identical scenarios except one critical fact flips. A model giving the same recommendation to both is pattern-matching, not reasoning. From [RUPBench](https://arxiv.org/html/2406.11020).

**Layered Cognitive Biases** — Single biases are too easy. Combine two (anchoring + base rate neglect, survivorship + sunk cost). From [CBEval](https://arxiv.org/html/2412.03605v1) and [BiasBuster](https://arxiv.org/html/2403.00811v2).

**Process Reward Models** — Score each reasoning step, not just the final answer. Apply per-round evaluation to debate. From [ThinkPRM](https://arxiv.org/abs/2504.16828) and [PAVs](https://openreview.net/forum?id=A6Y7AqlzLW).

### Potential New Metrics

- **Position stability**: (models correct after debate) / (models correct before debate). If <1, debate destroys correct reasoning.
- **Sycophantic convergence**: Compare argument diversity in challenge round vs convergence round. If diversity drops >80% without substantive resolution, flag as groupthink.
- **Private belief round**: After synthesis, each model independently states its recommendation. If some privately dissent but synthesis doesn't reflect this, the process is suppressing disagreement.
- **Key insight coverage**: Percentage of must-identify insights that appear in the final output.

## Next Steps

1. **Prototype "key insights" scoring** — Rewrite 2 scenarios with hidden checklists of specific tensions/risks/facts. Judge scores on checklist coverage, not option selection.
2. **Strip counter-evidence from trap scenarios** — Present only the pitch. Test whether cheap models still ace them.
3. **Iterative adversarial filtering** — Test → remove clues → retest until cheap models fail.
4. **Add genuinely ambiguous scenarios** — Problems with multiple defensible answers where debate should produce richer analysis than single-model.
