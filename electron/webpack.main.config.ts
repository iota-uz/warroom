import type { Configuration } from "webpack";

export const mainConfig: Configuration = {
  entry: "./src/main/index.ts",
  module: {
    rules: [
      {
        test: /\.tsx?$/,
        exclude: /node_modules/,
        loader: "ts-loader",
      },
      {
        test: /\.node$/,
        use: "node-loader",
      },
    ],
  },
  resolve: {
    extensions: [".js", ".ts", ".json"],
  },
};
