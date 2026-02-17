import type { ForgeConfig } from "@electron-forge/shared-types";
import { MakerDMG } from "@electron-forge/maker-dmg";
import { MakerSquirrel } from "@electron-forge/maker-squirrel";
import { PublisherGithub } from "@electron-forge/publisher-github";
import { WebpackPlugin } from "@electron-forge/plugin-webpack";
import { mainConfig } from "./webpack.main.config";
import { rendererConfig } from "./webpack.renderer.config";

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
    new WebpackPlugin({
      mainConfig,
      devContentSecurityPolicy:
        "default-src 'self' 'unsafe-inline' data:; script-src 'self' 'unsafe-eval' 'unsafe-inline' data:; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; font-src https://fonts.gstatic.com; img-src 'self' data:;",
      renderer: {
        config: rendererConfig,
        entryPoints: [
          {
            html: "./src/renderer/index.html",
            js: "./src/renderer/src/main.tsx",
            name: "main_window",
            preload: {
              js: "./src/preload/index.ts",
            },
          },
        ],
      },
    }),
  ],
};

export default config;
