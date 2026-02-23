import { app, dialog, ipcMain, shell, BrowserWindow } from "electron";
import { writeFile } from "node:fs/promises";
import { GoBridge } from "./go-bridge";

export function setupIPC(bridge: GoBridge, getWindow: () => BrowserWindow | null): void {
  // Debate methods — forward to Go via JSON-RPC
  ipcMain.handle("debate:initialize", async (_event, params) => {
    return bridge.request("initialize", params);
  });

  ipcMain.handle("debate:submitTopic", async (_event, topic: string) => {
    return bridge.request("submitTopic", { topic });
  });

  ipcMain.handle("debate:answerUser", async (_event, toolCallID: string, answer: string) => {
    return bridge.request("answerUser", { toolCallID, answer });
  });

  ipcMain.handle("debate:forceVote", async () => {
    return bridge.request("forceVote");
  });

  ipcMain.handle("debate:operatorMessage", async (_event, message: string) => {
    return bridge.request("operatorMessage", { message });
  });

  ipcMain.handle("debate:shutdown", async () => {
    return bridge.request("shutdown");
  });

  // Config/sessions
  ipcMain.handle("config:get", async () => {
    return bridge.request("getConfig");
  });

  ipcMain.handle("sessions:list", async () => {
    return bridge.request("listSessions");
  });

  ipcMain.handle("sessions:get", async (_event, id: string) => {
    return bridge.request("getSession", { id });
  });

  // Desktop features
  ipcMain.handle("app:openSessionsFolder", () => {
    const sessionsPath = app.isPackaged
      ? `${app.getPath("userData")}/sessions`
      : `${process.cwd()}/sessions`;
    return shell.openPath(sessionsPath);
  });

  ipcMain.handle("app:quit", () => {
    app.quit();
  });

  // F08: Restart the Go backend process
  ipcMain.handle("app:restartBackend", () => {
    bridge.kill();
    try {
      bridge.start();
    } catch (err) {
      console.error("[ipc] failed to restart backend:", err);
      throw err;
    }
  });

  // F11: Set API key and restart backend with it
  ipcMain.handle("app:setApiKey", (_event, apiKey: string) => {
    if (!apiKey || !apiKey.trim()) {
      throw new Error("API key cannot be empty");
    }
    bridge.kill();
    try {
      bridge.start({ apiKey: apiKey.trim() });
    } catch (err) {
      console.error("[ipc] failed to start backend with new API key:", err);
      throw err;
    }
  });

  // F30: Native save file dialog
  ipcMain.handle("app:saveFile", async (_event, filename: string, content: string) => {
    const win = getWindow() ?? BrowserWindow.getFocusedWindow();
    if (!win) return null;
    const result = await dialog.showSaveDialog(win, {
      defaultPath: filename,
      filters: [{ name: "Markdown", extensions: ["md"] }],
    });
    if (result.canceled || !result.filePath) return null;
    await writeFile(result.filePath, content, "utf-8");
    return result.filePath;
  });

  // Forward Go notifications to renderer
  bridge.onNotification((method, params) => {
    const win = getWindow();
    if (win && !win.isDestroyed()) {
      win.webContents.send("go:notification", method, params);
    }
  });
}
