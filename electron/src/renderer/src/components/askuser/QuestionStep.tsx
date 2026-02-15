import type { AskUserQuestion } from "../../types/protocol";
import type { QuestionAnswer } from "./formatAnswers";

interface QuestionStepProps {
  question: AskUserQuestion;
  answer: QuestionAnswer;
  onToggle: (optIndex: number) => void;
  onCustomText: (text: string) => void;
  isSingleSimple: boolean;
  onImmediateSubmit?: (text: string) => void;
  stepIndex: number;
}

export function QuestionStep({
  question,
  answer,
  onToggle,
  onCustomText,
  isSingleSimple,
  onImmediateSubmit,
  stepIndex,
}: QuestionStepProps) {
  const isOtherSelected =
    answer.selected.size === 0 && answer.customText !== "";

  return (
    <>
      {/* Question text */}
      <div className="px-4 pb-2">
        <p className="text-sm leading-relaxed text-text font-body">
          {question.question}
        </p>
        {question.multiSelect && (
          <p className="mt-0.5 text-[11px] text-muted italic">
            Select all that apply
          </p>
        )}
      </div>

      {/* Options as radio/checkbox cards */}
      {question.options.length > 0 && (
        <div className="px-4 pb-1.5 space-y-1">
          {question.options.map((opt, j) => {
            const isSelected = answer.selected.has(j);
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
                    question.multiSelect ? "rounded-[3px]" : "rounded-full",
                    isSelected
                      ? "bg-accent border-accent text-base"
                      : "border border-border-bright group-hover:border-muted",
                  ].join(" ")}
                >
                  {isSelected &&
                    (question.multiSelect ? (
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
                  type={question.multiSelect ? "checkbox" : "radio"}
                  name={`question-${stepIndex}`}
                  checked={isSelected}
                  aria-checked={isSelected}
                  aria-label={opt.label}
                  onChange={() => onToggle(j)}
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
                question.multiSelect ? "rounded-[3px]" : "rounded-full",
                isOtherSelected
                  ? "bg-accent border-accent text-base"
                  : "border border-border-bright group-hover:border-muted",
              ].join(" ")}
            >
              {isOtherSelected &&
                (question.multiSelect ? (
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
              type={question.multiSelect ? "checkbox" : "radio"}
              name={`question-${stepIndex}`}
              checked={isOtherSelected}
              aria-checked={isOtherSelected}
              aria-label="Other"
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
        <div className={question.options.length > 0 ? "pl-7" : ""}>
          <input
            type="text"
            value={answer.customText}
            onChange={(e) => onCustomText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === "Enter" && isSingleSimple) {
                const text = answer.customText.trim();
                if (text) {
                  onImmediateSubmit?.(text);
                }
              }
            }}
            placeholder="Or type your own response..."
            className="w-full bg-base border border-border-dim rounded-md px-3 py-2 text-text text-sm font-body placeholder:text-subtle focus:outline-none focus:ring-1 focus:ring-accent/50 focus:border-accent/40 transition-all duration-200"
          />
        </div>
      </div>
    </>
  );
}
