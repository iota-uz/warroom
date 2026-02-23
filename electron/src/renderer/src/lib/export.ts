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

/** Export markdown via native save dialog, with clipboard copy as fallback. */
export async function copyOrDownload(
  markdown: string,
  filename: string,
): Promise<boolean> {
  // F30: Try native save dialog first
  try {
    const savedPath = await window.electronAPI.saveFile(filename, markdown);
    if (savedPath) return true;
    // User cancelled save dialog — fall through to clipboard
  } catch {
    // saveFile not available — fall through to clipboard
  }

  try {
    await navigator.clipboard.writeText(markdown);
    return true; // copied
  } catch {
    return false;
  }
}
