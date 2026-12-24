# Kimi Glance（一瞥）

一个基于 [MyGo](https://github.com/egoist/mygo)（Go + WebView）编写的轻量桌面悬浮小工具，随时扫一眼就能知道 **Kimi Code** 的套餐额度、消耗速度和当前会话状态。

![平台](https://img.shields.io/badge/platform-Windows%20%7C%20macOS%20%7C%20Linux-blue)

<p align="left">
  <img src="docs/PixPin_2026-12-24_14-00-11.jpg" alt="紧凑悬浮卡" width="316" />
</p>

## 发版

推送 `v*` tag 会触发 GitHub Actions 自动构建签名更新包并上传到对应 Draft Release，在 GitHub 上点 **Publish** 后客户端自动收到更新（仓库需配置 Secret `MYGO_UPDATER_PRIVATE_KEY`，且 `CHANGELOG.md` 含对应 `## x.y.z` 小节）：

```bash
git tag v1.0.1 && git push origin v1.0.1
```

应用内默认每 12 小时自动检查更新，也可在托盘菜单「检查更新…」或设置窗口中手动检查。
