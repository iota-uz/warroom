import { useState, useCallback } from "react";
import type { AskUserQuestion } from "../../types/protocol";
import { formatAnswers, type QuestionAnswer } from "./formatAnswers";
import { QuestionStep } from "./QuestionStep";

interface AskUserOverlayProps {
  argsJSON: string;
  toolCallID: string;
  onAnswer: (toolCallID: string, answer: string) => void;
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
      return { ...a, selected: next, customText: "" };
    });
  };

  const setCustomText = (text: string) => {
    updateAnswer(currentStep, (a) => ({
      ...a,
      selected: new Set<number>(),
      customText: text,
    }));
  };

  const hasAnswer = (a: QuestionAnswer) =>
    a.selected.size > 0 || a.customText.trim() !== "";

  const handleSubmit = () => {
    const formatted = formatAnswers(questions, answers);
    if (formatted && formatted !== "(no answer)") {
      onAnswer(toolCallID, formatted);
    }
  };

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

        <QuestionStep
          question={currentQ}
          answer={currentA}
          onToggle={handleOptionClick}
          onCustomText={setCustomText}
          isSingleSimple={isSingleSimple}
          onImmediateSubmit={(text) =>
            onAnswer(toolCallID, `${currentQ.header}: ${text}`)
          }
          stepIndex={currentStep}
        />

        {/* Footer with navigation */}
        <div className="flex items-center justify-between gap-2 px-4 pt-1 pb-3">
          <div>
            {!isFirstStep && (
              <button
                type="button"
                onClick={handleBack}
                className="cursor-pointer flex items-center gap-1 px-2.5 py-1.5 text-xs text-muted hover:text-text font-display tracking-wider rounded-md hover:bg-surface-2 transition-colors"
              >
                &larr; BACK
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
            {isLastStep || totalSteps === 1 ? "TRANSMIT" : "NEXT \u2192"}
          </button>
        </div>
      </form>
    </div>
  );
}
