import type { AskUserQuestion } from "../../types/protocol";

export interface QuestionAnswer {
  selected: Set<number>;
  customText: string;
}

export function formatAnswers(
  questions: AskUserQuestion[],
  answers: QuestionAnswer[],
): string {
  const parts: string[] = [];
  for (let i = 0; i < questions.length; i++) {
    const q = questions[i];
    const a = answers[i];
    if (!a) continue;

    const answerParts: string[] = [];
    for (const idx of a.selected) {
      if (idx < q.options.length) {
        answerParts.push(q.options[idx].label);
      }
    }
    if (a.customText.trim()) {
      answerParts.push(a.customText.trim());
    }

    const ansText =
      answerParts.length > 0 ? answerParts.join(", ") : "(no answer)";
    parts.push(`${q.header}: ${ansText}`);
  }
  return parts.join("\n");
}
