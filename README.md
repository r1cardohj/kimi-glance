# Kimi Glance（一瞥）

一个基于 [MyGo](https://github.com/egoist/mygo)（Go + WebView）编写的轻量桌面悬浮小工具，随时扫一眼就能知道 **Kimi Code** 的套餐额度、消耗速度和当前会话状态。

[项目主页](https://r1cardohj.github.io/kimi-glance/)

![平台](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux%20%7C%20Android-blue)

<p align="left">
  <img src="docs/PixPin_2026-12-24_14-00-11.jpg" alt="紧凑悬浮卡" width="316" />
</p>

## 下载

- [Windows-x64](https://github.com/r1cardohj/kimi-glance/releases/latest/download/kimi-glance-setup-windows-amd64.exe) (~5MB)
- [macOS Apple Silicon（arm64）DMG](https://github.com/r1cardohj/kimi-glance/releases/latest/download/kimi-glance-macos-arm64.dmg) (~5MB)
- [Android arm64 APK](https://github.com/r1cardohj/kimi-glance/releases/latest/download/kimi-glance-android-arm64.apk)（Android 8.0+，arm64-v8a 正式签名安装包）

macOS 也可以使用安装脚本一键安装到 `/Applications`（自动校验签名，支持后续自动更新）：

```sh
curl -fsSL https://github.com/r1cardohj/kimi-glance/releases/latest/download/install.sh | sh
```

DMG 为 ad-hoc 签名且未公证；如果首次打开被 Gatekeeper 拦截，请右键 `Kimi Glance.app` 选择「打开」。目前未提供 Linux 安装包。


## 安卓小组件

安卓版与 MyGo Android 工程一起构建，小组件代码位于 `modules/androidwidget` 原生模块中。OAuth、Token 刷新、额度解析与官方远程会话协议集中在纯 Go 包 `internal/kimiapi`，桌面鉴权和 Android Go 服务共用。小组件使用毛玻璃面板和桌面版的两列额度 + 底部会话条布局，后台通过 WorkManager 独立刷新；由于 MyGo 的后台入口会启动完整 UI 主程序，无界面 Worker 只保留一层精简的 Token 续期与额度拉取。官方远程控制页面从小组件「远程」入口打开。

<p align="left">
  <img src="docs/android-widget.jpg" alt="安卓毛玻璃桌面小组件实机效果" width="300" />
</p>

### 构建和运行

构建环境需要 JDK 17+、Android SDK Platform 36 和 NDK r27 或更新版本。

```bash
bun install --frozen-lockfile
bun run build -- -platform android
```

默认输出目录为 `build/android/`（由 `mygo.config.ts` 的 `out` 决定）。开发阶段可在已连接的模拟器或真机上运行：

```bash
bun run dev -- -platform android
```

安装后在桌面长按空白处添加 `Kimi Glance` 小组件，或在 App 底部点击「添加到桌面」。首次打开 App 会进入官方 **OAuth 设备授权（RFC 8628）**：

1. 点击「打开官方授权页」，在 kimi.com / kimi.ai 页面确认验证码并授权。
2. App 自动轮询获取 Access Token 与 Refresh Token，使用 Android Keystore 加密保存并自动续期。
3. 同时调用官方 `/auth/exchange` 同步网页版会话 Cookie，并通过 `/v1/remote/devices` 自动发现在线远程设备；多台设备在线时可在 App 中切换，无需填写链接或 API Key。
4. 点击小组件「远程」或 App「打开」会在内置 WebView 中直接打开已登录的官方 Remote Control 页面。

WorkManager 周期刷新最短为 15 分钟，实际触发时间可能受系统省电策略影响；小组件刷新按钮和 App 刷新按钮可立即拉取。数据拉取失败时小组件保留最后一次成功数据并标记刷新失败。
