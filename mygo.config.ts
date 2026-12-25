import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "Kimi Glance",
  // 已启用自动更新签名，发布后切勿再修改 identifier（签名会绑定它）。
  identifier: "app.kimiglance.desktop",
  version: "1.1.2",
  updates: {
    publicKey: "YSUyje26j4FDSjR3G3gY3h1VrYyeNNEjoA1VbqMf3pc=",
    github: "r1cardohj/kimi-glance",
  },
  devUrl: "http://localhost:5173",
  devCommand: "bun run dev:web",
  buildCommand: "bun run build:web",
  android: {
    identifier: "app.kimiglance.android",
    minSdk: 26,
    cleartextLocalhost: true,
    splash: "#0B1120",
    splashDark: "#0B1120",
  },
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
});
