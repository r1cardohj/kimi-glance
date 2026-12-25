import { defineConfig } from "mygo-cli";

export default defineConfig({
  name: "Kimi Glance",
  // 已启用自动更新签名，发布后切勿再修改 identifier（签名会绑定它）。
  identifier: "app.kimiglance.desktop",
  version: "1.1.5",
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
    keystore: process.env.ANDROID_KEYSTORE_PATH || undefined,
    keyAlias: process.env.ANDROID_KEY_ALIAS || undefined,
    cleartextLocalhost: true,
    splash: "#F3F5F9",
    splashDark: "#0E131C",
  },
  frontendDist: "dist",
  bindings: "src/mygo.ts",
  out: "build",
});
