import type { ForgeConfig } from "@electron-forge/shared-types";
import { MakerDMG } from "@electron-forge/maker-dmg";
import { MakerSquirrel } from "@electron-forge/maker-squirrel";
import { PublisherGithub } from "@electron-forge/publisher-github";
import { VitePlugin } from "@electron-forge/plugin-vite";

const config: ForgeConfig = {
  packagerConfig: {
    name: "War Room",
    executableName: "warroom",
    icon: "./resources/icon",
    extraResource: (() => {
      if (process.platform === "darwin") {
        return ["./resources/bin/darwin-universal/warroom"];
      }
      if (process.platform === "win32") {
        return ["./resources/bin/windows-amd64/warroom.exe"];
      }
      return [];
    })(),
    asar: true,
  },
  makers: [
    new MakerDMG({
      format: "ULFO",
    }),
    new MakerSquirrel({
      name: "warroom",
    }),
  ],
  publishers: [
    new PublisherGithub({
      repository: {
        owner: "iota-uz",
        name: "warroom",
      },
      prerelease: false,
      draft: true,
    }),
  ],
  plugins: [
    new VitePlugin({
      build: [
        {
          entry: "src/main/index.ts",
          config: "vite.main.config.ts",
          target: "main",
        },
        {
          entry: "src/preload/index.ts",
          config: "vite.preload.config.ts",
          target: "preload",
        },
      ],
      renderer: [
        {
          name: "main_window",
          config: "src/renderer/vite.config.ts",
        },
      ],
    }),
  ],
};

export default config;
