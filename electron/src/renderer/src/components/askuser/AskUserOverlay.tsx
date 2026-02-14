import { useState, useCallback } from "react";
import type { AskUserQuestion } from "../../types/protocol";

interface AskUserOverlayProps {
  argsJSON: string;
  toolCallID: string;
  onAnswer: (toolCallID: string, answer: string) => void;
}

interface QuestionAnswer {
  selected: Set<number>;
  customText: string;
}

function formatAnswers(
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

export function AskUserOverlay({
  argsJSON,
  toolCallID,
  onAnswer,
}: AskUserOverlayProps) {
  let parsed: { questions?: AskUserQuestion[] } = {};
  try {
    parsed = JSON.parse(argsJSON);
  } catch {
    // Fallback: treat as single question
  }

  const questions: AskUserQuestion[] = parsed.questions ?? [
    { question: argsJSON, header: "Answer", options: [], multiSelect: false },
  ];

  const totalSteps = questions.length;

  const [currentStep, setCurrentStep] = useState(0);
  const [answers, setAnswers] = useState<QuestionAnswer[]>(() =>
    questions.map(() => ({ selected: new Set<number>(), customText: "" })),
  );

  const currentQ = questions[currentStep];
  const currentA = answers[currentStep];
  const isFirstStep = currentStep === 0;
  const isLastStep = currentStep === totalSteps - 1;

  const updateAnswer = useCallback(
    (index: number, updater: (a: QuestionAnswer) => QuestionAnswer) => {
      setAnswers((prev) => prev.map((a, i) => (i === index ? updater(a) : a)));
    },
    [],
  );

  const toggleOption = (optIndex: number) => {
    updateAnswer(currentStep, (a) => {
      const next = new Set(a.selected);
      if (currentQ.multiSelect) {
        if (next.has(optIndex)) next.delete(optIndex);
        else next.add(optIndex);
      } else {
        next.clear();
        next.add(optIndex);
      }
      // Clear custom text when selecting a predefined option
      return { ...a, selected: next, customText: "" };
    });
  };

  const setCustomText = (text: string) => {
    updateAnswer(currentStep, (a) => ({
      ...a,
      selected: new Set<number>(), // Deselect predefined options
      customText: text,
    }));
  };

  const hasAnswer = (a: QuestionAnswer) =>
    a.selected.size > 0 || a.customText.trim() !== "";
  const isOtherSelected =
    currentA.selected.size === 0 && currentA.customText !== "";

  const handleSubmit = () => {
    const formatted = formatAnswers(questions, answers);
    if (formatted && formatted !== "(no answer)") {
      onAnswer(toolCallID, formatted);
    }
  };

  // Single-question shortcut: submit immediately on option click
  const isSingleSimple = totalSteps === 1 && !currentQ.multiSelect;
  const handleOptionClick = (optIndex: number) => {
    if (isSingleSimple) {
      const label = currentQ.options[optIndex]?.label;
      if (label) {
        onAnswer(toolCallID, `${currentQ.header}: ${label}`);
      }
    } else {
      toggleOption(optIndex);
    }
  };

  const handleNext = () => {
    if (isLastStep) {
      handleSubmit();
    } else {
      setCurrentStep(currentStep + 1);
    }
  };

  const handleBack = () => {
    if (!isFirstStep) {
      setCurrentStep(currentStep - 1);
    }
  };

  const handleFormSubmit = (e: React.FormEvent) => {
    e.preventDefault();
    handleNext();
  };

  if (!currentQ) return null;

  const canProceed = hasAnswer(currentA);

  return (
    <div className="animate-slide-up rounded-lg border border-accent/30 bg-surface overflow-hidden">
      <form onSubmit={handleFormSubmit}>
        {/* Header */}
        <div className="flex items-center gap-2.5 px-4 pt-3 pb-2">
          <div className="w-1.5 h-1.5 rounded-full bg-accent animate-pulse-dot" />
          <div className="flex-1 min-w-0 flex items-center gap-2">
            <span className="font-display text-[11px] font-semibold uppercase tracking-[0.2em] text-accent">
              Intel Request
            </span>
            {totalSteps > 1 && (
              <span className="text-[11px] tabular-nums text-muted font-mono">
                {currentStep + 1}/{totalSteps}
              </span>
            )}
          </div>
        </div>

        {/* Progress bar for multi-step */}
        {totalSteps > 1 && (
          <div className="flex items-center gap-1 px-4 pb-2">
            {questions.map((_, index) => {
              const isCompleted = index < currentStep;
              const isCurrent = index === currentStep;
              return (
                <div
                  key={index}
                  className={[
                    "h-0.5 rounded-full transition-all duration-300",
                    isCurrent
                      ? "flex-[2] bg-accent"
                      : isCompleted
                        ? "flex-1 bg-accent/60"
                        : "flex-1 bg-border-dim",
                  ].join(" ")}
                />
              );
            })}
          </div>
        )}

        {/* Question text */}
        <div className="px-4 pb-2">
          <p className="text-sm leading-relaxed text-text font-body">
            {currentQ.question}
          </p>
          {currentQ.multiSelect && (
            <p className="mt-0.5 text-[11px] text-muted italic">
              Select all that apply
            </p>
          )}
        </div>

        {/* Options as radio/checkbox cards */}
        {currentQ.options.length > 0 && (
          <div className="px-4 pb-1.5 space-y-1">
            {currentQ.options.map((opt, j) => {
              const isSelected = currentA.selected.has(j);
              return (
                <label
                  key={j}
                  className={[
                    "group flex items-start gap-3 px-3 py-2 rounded-md cursor-pointer",
                    "border transition-all duration-150",
                    isSelected
                      ? "border-accent/40 bg-accent/5"
                      : "border-transparent hover:border-border-bright hover:bg-surface-2/50",
                  ].join(" ")}
                >
                  {/* Radio / Checkbox indicator */}
                  <span
                    className={[
                      "flex-shrink-0 flex items-center justify-center w-4 h-4 mt-0.5 transition-all duration-150",
                      currentQ.multiSelect ? "rounded-[3px]" : "rounded-full",
                      isSelected
                        ? "bg-accent border-accent text-base"
                        : "border border-border-bright group-hover:border-muted",
                    ].join(" ")}
                  >
                    {isSelected &&
                      (currentQ.multiSelect ? (
                        <svg
                          className="w-2.5 h-2.5"
                          viewBox="0 0 12 12"
                          fill="none"
                        >
                          <path
                            d="M2.5 6L5 8.5L9.5 3.5"
                            stroke="currentColor"
                            strokeWidth="2"
                            strokeLinecap="round"
                            strokeLinejoin="round"
                          />
                        </svg>
                      ) : (
                        <span className="w-1.5 h-1.5 rounded-full bg-base" />
                      ))}
                  </span>
                  <input
                    type={currentQ.multiSelect ? "checkbox" : "radio"}
                    name={`question-${currentStep}`}
                    checked={isSelected}
                    onChange={() => handleOptionClick(j)}
                    className="sr-only"
                  />
                  <div className="flex-1 min-w-0">
                    <span
                      className={[
                        "text-sm transition-colors duration-150 font-body",
                        isSelected ? "text-text-bright font-medium" : "text-text",
                      ].join(" ")}
                    >
                      {opt.label}
                    </span>
                    {opt.description && (
                      <span className="block text-[11px] text-muted mt-0.5 leading-snug">
                        {opt.description}
                      </span>
                    )}
                  </div>
                </label>
              );
            })}

            {/* "Other" option */}
            <label
              className={[
                "group flex items-center gap-3 px-3 py-2 rounded-md cursor-pointer",
                "border transition-all duration-150",
                isOtherSelected
                  ? "border-accent/40 bg-accent/5"
                  : "border-transparent hover:border-border-bright hover:bg-surface-2/50",
              ].join(" ")}
            >
              <span
                className={[
                  "flex-shrink-0 flex items-center justify-center w-4 h-4 transition-all duration-150",
                  currentQ.multiSelect ? "rounded-[3px]" : "rounded-full",
                  isOtherSelected
                    ? "bg-accent border-accent text-base"
                    : "border border-border-bright group-hover:border-muted",
                ].join(" ")}
              >
                {isOtherSelected &&
                  (currentQ.multiSelect ? (
                    <svg
                      className="w-2.5 h-2.5"
                      viewBox="0 0 12 12"
                      fill="none"
                    >
                      <path
                        d="M2.5 6L5 8.5L9.5 3.5"
                        stroke="currentColor"
                        strokeWidth="2"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                      />
                    </svg>
                  ) : (
                    <span className="w-1.5 h-1.5 rounded-full bg-base" />
                  ))}
              </span>
              <input
                type={currentQ.multiSelect ? "checkbox" : "radio"}
                name={`question-${currentStep}`}
                checked={isOtherSelected}
                onChange={() => {
                  /* Handled by text input focus/change */
                }}
                className="sr-only"
              />
              <span
                className={[
                  "text-sm transition-colors duration-150 font-body",
                  isOtherSelected ? "text-text-bright font-medium" : "text-muted",
                ].join(" ")}
              >
                Other
              </span>
            </label>
          </div>
        )}

        {/* Free text input */}
        <div className="px-4 pb-2">
          <div className={currentQ.options.length > 0 ? "pl-7" : ""}>
            <input
              type="text"
              value={currentA.customText}
              onChange={(e) => setCustomText(e.target.value)}
              onKeyDown={(e) => {
                if (e.key === "Enter" && isSingleSimple) {
                  const text = currentA.customText.trim();
                  if (text) {
                    onAnswer(toolCallID, `${currentQ.header}: ${text}`);
                  }
                }
              }}
              placeholder="Or type your own response..."
              className="w-full bg-base border border-border-dim rounded-md px-3 py-2 text-text text-sm font-body placeholder:text-subtle focus:outline-none focus:ring-1 focus:ring-accent/50 focus:border-accent/40 transition-all duration-200"
            />
          </div>
        </div>

        {/* Footer with navigation */}
        <div className="flex items-center justify-between gap-2 px-4 pt-1 pb-3">
          <div>
            {!isFirstStep && (
              <button
                type="button"
                onClick={handleBack}
                className="cursor-pointer flex items-center gap-1 px-2.5 py-1.5 text-xs text-muted hover:text-text font-display tracking-wider rounded-md hover:bg-surface-2 transition-colors"
              >
                ← BACK
              </button>
            )}
          </div>

          <button
            type="submit"
            disabled={!canProceed && !isSingleSimple}
            className={[
              "font-display font-semibold tracking-wider px-4 py-2 rounded-md text-xs transition-all duration-150 cursor-pointer",
              canProceed || isSingleSimple
                ? "bg-accent hover:bg-accent-dim text-base"
                : "bg-surface-2 text-subtle cursor-not-allowed",
            ].join(" ")}
          >
            {isLastStep || totalSteps === 1 ? "TRANSMIT" : "NEXT →"}
          </button>
        </div>
      </form>
    </div>
  );
}
