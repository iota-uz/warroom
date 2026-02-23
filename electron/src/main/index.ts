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

  // Notify the renderer when the Go process exits unexpectedly
  bridge.onProcessExit(() => {
    if ((app as typeof app & { isQuitting: boolean }).isQuitting) return;
    const win = getMainWindow();
    if (win && !win.isDestroyed()) {
      win.webContents.send("backend-exited");
    }
  });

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

  // F10: Minimize to tray on window close — macOS only.
  // On Windows, closing the window quits the app (standard behavior).
  if (process.platform === "darwin") {
    win.on("close", (event) => {
      if (!(app as typeof app & { isQuitting: boolean }).isQuitting) {
        event.preventDefault();
        win.hide();
      }
    });
  }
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
