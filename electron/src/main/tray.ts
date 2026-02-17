import { Tray, Menu, nativeImage, app, BrowserWindow } from "electron";
import path from "node:path";

let tray: Tray | null = null;

export function setupTray(getWindow: () => BrowserWindow | null): void {
  const iconPath = path.join(__dirname, "../../resources/icon.png");
  let icon = nativeImage.createFromPath(iconPath);

  // Use template image on macOS (auto-adapts to menu bar theme)
  if (process.platform === "darwin") {
    icon = icon.resize({ width: 16, height: 16 });
    icon.setTemplateImage(true);
  }

  tray = new Tray(icon);
  tray.setToolTip("War Room");

  const contextMenu = Menu.buildFromTemplate([
    {
      label: "Show",
      click: () => {
        const win = getWindow();
        if (win) {
          win.show();
          win.focus();
        }
      },
    },
    { type: "separator" },
    {
      label: "Quit",
      click: () => {
        app.quit();
      },
    },
  ]);

  tray.setContextMenu(contextMenu);

  tray.on("click", () => {
    const win = getWindow();
    if (win) {
      if (win.isVisible()) {
        win.focus();
      } else {
        win.show();
      }
    }
  });
}
