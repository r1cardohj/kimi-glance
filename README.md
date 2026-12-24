# Kimi Glance（一瞥）

一个基于 [MyGo](https://github.com/egoist/mygo)（Go + WebView）编写的轻量桌面悬浮小工具，随时扫一眼就能知道 **Kimi Code** 的套餐额度、消耗速度和当前会话状态。

[项目主页](https://r1cardohj.github.io/kimi-glance/)

![平台](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-blue)

<p align="left">
  <img src="docs/PixPin_2026-12-24_14-00-11.jpg" alt="紧凑悬浮卡" width="316" />
</p>

## 下载

- [Windows-x64](https://github.com/r1cardohj/kimi-glance/releases/latest/download/kimi-glance-setup-windows-amd64.exe) (~5MB)
- [macOS Apple Silicon（arm64）DMG](https://github.com/r1cardohj/kimi-glance/releases/latest/download/kimi-glance-macos-arm64.dmg) (~5MB)

macOS 也可以使用安装脚本一键安装到 `/Applications`（自动校验签名，支持后续自动更新）：

```sh
curl -fsSL https://github.com/r1cardohj/kimi-glance/releases/latest/download/install.sh | sh
```

DMG 为 ad-hoc 签名且未公证；如果首次打开被 Gatekeeper 拦截，请右键 `Kimi Glance.app` 选择「打开」。目前未提供 Linux 安装包。
