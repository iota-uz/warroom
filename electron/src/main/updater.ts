import { autoUpdater } from "electron-updater";
import { BrowserWindow, Notification } from "electron";

export function setupAutoUpdater(getWindow: () => BrowserWindow | null): void {
  autoUpdater.autoDownload = true;
  autoUpdater.autoInstallOnAppQuit = true;

  // Check for updates after a short delay, then every 4 hours.
  setTimeout(() => autoUpdater.checkForUpdates(), 10_000);
  setInterval(() => autoUpdater.checkForUpdates(), 4 * 60 * 60 * 1000);

  autoUpdater.on("update-available", (info) => {
    console.log("[updater] Update available:", info.version);
  });

  autoUpdater.on("update-downloaded", (info) => {
    console.log("[updater] Update downloaded:", info.version);

    // Show native notification
    if (Notification.isSupported()) {
      const notification = new Notification({
        title: "War Room Update Ready",
        body: `Version ${info.version} is ready. Restart to apply.`,
      });
      notification.on("click", () => {
        autoUpdater.quitAndInstall();
      });
      notification.show();
    }

    // Notify renderer
    const win = getWindow();
    if (win && !win.isDestroyed()) {
      win.webContents.send("update:downloaded", info.version);
    }
  });

  autoUpdater.on("error", (err) => {
    console.error("[updater] Error:", err);
  });
}
