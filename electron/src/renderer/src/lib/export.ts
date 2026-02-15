import type { TranscriptEvent } from "../types/protocol";

export function transcriptToMarkdown(
  transcript: TranscriptEvent[],
  topic?: string,
): string {
  const lines: string[] = [];
  if (topic) {
    lines.push(`# War Room: ${topic}`, "");
  }
  for (const ev of transcript) {
    const actor = ev.actor || ev.role;
    const content = (ev.content ?? "").trim();
    const prefix = ev.toolName ? ` [${ev.toolName}]` : "";
    lines.push(`**${actor.toUpperCase()}** (turn ${ev.turn})${prefix}`);
    if (content) lines.push(content);
    lines.push("");
  }
  return lines.join("\n");
}

export async function copyOrDownload(
  markdown: string,
  filename: string,
): Promise<boolean> {
  try {
    await navigator.clipboard.writeText(markdown);
    return true; // copied
  } catch {
    const blob = new Blob([markdown], { type: "text/markdown" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = filename;
    a.click();
    URL.revokeObjectURL(url);
    return false; // downloaded
  }
}
