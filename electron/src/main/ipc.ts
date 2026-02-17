import { ipcMain, shell, BrowserWindow } from "electron";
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
  ipcMain.handle("app:openSessionsFolder", async () => {
    const { app } = await import("electron");
    const sessionsPath = app.isPackaged
      ? `${app.getPath("userData")}/sessions`
      : `${process.cwd()}/sessions`;
    return shell.openPath(sessionsPath);
  });

  ipcMain.handle("app:quit", () => {
    const { app } = require("electron");
    app.quit();
  });

  // Forward Go notifications to renderer
  bridge.onNotification((method, params) => {
    const win = getWindow();
    if (win && !win.isDestroyed()) {
      win.webContents.send("go:notification", method, params);
    }
  });
}
