export interface ModelMeta {
  key: string;
  name: string;
  color: string;
  textClass: string;
  borderClass: string;
  bgClass: string;
  glowColor: string;
}

export const MODELS: ModelMeta[] = [
  {
    key: "deepseek",
    name: "DeepSeek",
    color: "var(--color-model-deepseek)",
    textClass: "text-model-deepseek",
    borderClass: "border-model-deepseek",
    bgClass: "bg-model-deepseek",
    glowColor: "#00d4aa",
  },
  {
    key: "kimi",
    name: "Kimi",
    color: "var(--color-model-kimi)",
    textClass: "text-model-kimi",
    borderClass: "border-model-kimi",
    bgClass: "bg-model-kimi",
    glowColor: "#ff6b9d",
  },
  {
    key: "gpt",
    name: "GPT",
    color: "var(--color-model-gpt)",
    textClass: "text-model-gpt",
    borderClass: "border-model-gpt",
    bgClass: "bg-model-gpt",
    glowColor: "#74b9ff",
  },
  {
    key: "opus",
    name: "Opus",
    color: "var(--color-model-opus)",
    textClass: "text-model-opus",
    borderClass: "border-model-opus",
    bgClass: "bg-model-opus",
    glowColor: "#ffa502",
  },
  {
    key: "gemini",
    name: "Gemini",
    color: "var(--color-model-gemini)",
    textClass: "text-model-gemini",
    borderClass: "border-model-gemini",
    bgClass: "bg-model-gemini",
    glowColor: "#a29bfe",
  },
  {
    key: "grok",
    name: "Grok",
    color: "var(--color-model-grok)",
    textClass: "text-model-grok",
    borderClass: "border-model-grok",
    bgClass: "bg-model-grok",
    glowColor: "#fd79a8",
  },
];

export const MODEL_MAP = new Map(MODELS.map((m) => [m.key, m]));

export function getModel(key: string): ModelMeta {
  return (
    MODEL_MAP.get(key) ?? {
      key,
      name: key,
      color: "var(--color-muted)",
      textClass: "text-muted",
      borderClass: "border-muted",
      bgClass: "bg-muted",
      glowColor: "#636e72",
    }
  );
}

export const ROUND_NAMES = [
  "RESEARCH",
  "PITCH",
  "CHALLENGE",
  "CONVERGENCE",
  "SYNTHESIS",
  "VOTE",
] as const;

export const PHASE_LABELS: Record<string, string> = {
  init: "INITIALIZING",
  api_key_setup: "API KEY SETUP",
  topic_input: "TOPIC INPUT",
  loading_topic: "LOADING TOPIC",
  resume_loading: "RESUMING",
  discovery: "DISCOVERY",
  ask_user: "INTEL REQUEST",
  smoke_test: "SMOKE TEST",
  round: "DEBATE",
  round_summary: "SUMMARIZING",
  round_automod: "AUTO-MOD",
  complete: "COMPLETE",
  error: "ERROR",
};
