import { app, BrowserWindow } from "electron";
import { GoBridge } from "./go-bridge";
import { createWindow, getMainWindow } from "./window";
import { setupIPC } from "./ipc";
import { setupMenu } from "./menu";
import { setupTray } from "./tray";
import { setupAutoUpdater } from "./updater";

// Handle Squirrel events on Windows (install/update/uninstall)
if (process.platform === "win32") {
  // eslint-disable-next-line @typescript-eslint/no-require-imports
  const started = require("electron-squirrel-startup");
  if (started) app.quit();
}

const bridge = new GoBridge();

app.whenReady().then(() => {
  // Start the Go backend
  bridge.start({ cheap: process.argv.includes("--cheap") });

  // Set up IPC handlers before creating the window
  setupIPC(bridge, getMainWindow);

  // Create the main window
  const win = createWindow();

  // Set up native chrome
  setupMenu(getMainWindow);
  setupTray(getMainWindow);

  // Auto-updates (only in packaged app)
  if (app.isPackaged) {
    setupAutoUpdater(getMainWindow);
  }

  // On macOS, re-create window when dock icon is clicked
  app.on("activate", () => {
    if (BrowserWindow.getAllWindows().length === 0) {
      createWindow();
    }
  });

  // Minimize to tray on window close (instead of quitting)
  win.on("close", (event) => {
    if (!(app as typeof app & { isQuitting: boolean }).isQuitting) {
      event.preventDefault();
      win.hide();
    }
  });
});

// Mark the app as quitting to allow window close
app.on("before-quit", () => {
  (app as typeof app & { isQuitting: boolean }).isQuitting = true;
  bridge.kill();
});

// Quit when all windows are closed (except on macOS)
app.on("window-all-closed", () => {
  if (process.platform !== "darwin") {
    app.quit();
  }
});
