import { defineConfig } from "vite";

export default defineConfig({
  build: {
    rollupOptions: {
      external: ["electron", "electron-updater", "electron-window-state"],
    },
  },
});
