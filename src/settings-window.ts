import { isMyGo } from "mygo-runtime";
import { Monitor, events } from "./mygo";
import type { Settings } from "./mygo";
import { icons } from "./icons";
import { openOAuthLoginDialog } from "./oauth-login";

let settings: Settings = {
  intervalSec: 60,
  alwaysOnTop: true,
  desktopWidget: false,
  desktopAutoAlign: true,
  theme: "system",
  opacity: 100,
  notifyEnabled: true,
  approvalNotify: true,
  alertPercent: 80,
  glassUI: false,
  expanded: false,
  hasPosition: false,
  positionX: 0,
  positionY: 0,
  homeDir: "",
  apiKey: "",
  autoUpdate: true,
};

let saveTimer: ReturnType<typeof setTimeout> | null = null;
let saveChain: Promise<void> = Promise.resolve();

function el<T extends HTMLElement = HTMLElement>(id: string): T {
  return document.getElementById(id) as T;
}

function applyTheme(theme: string) {
  document.documentElement.dataset.colorScheme = theme;
}

function applyLocalTheme(theme: string) {
  applyTheme(theme);
  document.body.classList.toggle("glass-ui", settings.glassUI);
}

function syncThemeSeg(theme: string) {
  document.querySelectorAll<HTMLButtonElement>("#sThemeSeg .seg-btn").forEach((b) => {
    b.classList.toggle("active", b.dataset.theme === theme);
  });
}

function fillForm() {
  el<HTMLSelectElement>("sInterval").value = String(settings.intervalSec);
  el<HTMLSelectElement>("sAlert").value = String(settings.alertPercent);
  el<HTMLInputElement>("sHomeDir").value = settings.homeDir;
  el<HTMLInputElement>("sApiKey").value = settings.apiKey;
  el<HTMLInputElement>("sOpacity").value = String(settings.opacity);
  el("sOpacityVal").textContent = `${settings.opacity}%`;
  el("sOnTop").classList.toggle("on", settings.alwaysOnTop);
  el("sDesktopWidget").classList.toggle("on", settings.desktopWidget);
  el<HTMLButtonElement>("sOnTop").disabled = settings.desktopWidget;
  el("sOnTop").classList.toggle("disabled", settings.desktopWidget);
  syncDesktopLayoutOptions();
  el("sNotify").classList.toggle("on", settings.notifyEnabled);
  el("sApprovalNotify").classList.toggle("on", settings.approvalNotify);
  el("sGlass").classList.toggle("on", settings.glassUI);
  el("sAutoUpdate").classList.toggle("on", settings.autoUpdate);
  syncThemeSeg(settings.theme);
  applyLocalTheme(settings.theme);
}

function syncDesktopLayoutOptions() {
  el("sDesktopAutoAlign").classList.toggle("on", settings.desktopAutoAlign);
  const modeVisible = el("sDesktopWidgetRow").style.display !== "none";
  el("sDesktopLayoutOptions").style.display = settings.desktopWidget && modeVisible ? "block" : "none";
}

function buildNext(): Settings {
  return {
    ...settings,
    intervalSec: Number(el<HTMLSelectElement>("sInterval").value),
    theme: settings.theme,
    alwaysOnTop: el("sOnTop").classList.contains("on"),
    desktopWidget: el("sDesktopWidget").classList.contains("on"),
    desktopAutoAlign: el("sDesktopAutoAlign").classList.contains("on"),
    opacity: Number(el<HTMLInputElement>("sOpacity").value),
    notifyEnabled: el("sNotify").classList.contains("on"),
    approvalNotify: el("sApprovalNotify").classList.contains("on"),
    alertPercent: Number(el<HTMLSelectElement>("sAlert").value),
    glassUI: el("sGlass").classList.contains("on"),
    autoUpdate: el("sAutoUpdate").classList.contains("on"),
    homeDir: el<HTMLInputElement>("sHomeDir").value,
    apiKey: el<HTMLInputElement>("sApiKey").value,
  };
}

function scheduleSave(delayMs = 0) {
  el("swSaved").textContent = "正在保存…";
  if (saveTimer) clearTimeout(saveTimer);
  saveTimer = setTimeout(() => {
    saveTimer = null;
    const next = buildNext();
    saveChain = saveChain.then(async () => {
      try {
        if (isMyGo()) {
          settings = await Monitor.saveSettings(next);
        } else {
          settings = next;
        }
        applyLocalTheme(settings.theme);
        const now = new Date();
        const hhmmss = `${String(now.getHours()).padStart(2, "0")}:${String(now.getMinutes()).padStart(2, "0")}:${String(now.getSeconds()).padStart(2, "0")}`;
        el("swSaved").textContent = `已保存 ${hhmmss}`;
      } catch (err) {
        el("swSaved").textContent = "保存失败";
        console.error("save settings failed", err);
      }
    });
  }, delayMs);
}

export async function mountSettingsWindow() {
  document.title = "Kimi Glance 设置";
  document.body.classList.add("settings-page");

  const app = document.querySelector<HTMLDivElement>("#app")!;
  app.innerHTML = `
    <div class="settings-win">
      <div class="sw-header">
        <span class="sw-logo">${icons.face}</span>
        <div>
          <div class="sw-title">悬浮窗设置</div>
          <div class="sw-sub">修改后自动保存并立即应用到桌面悬浮窗</div>
        </div>
      </div>
      <div class="sw-body">
        <div class="setting-field">
          <div class="setting-label-row"><span>自动刷新间隔</span><span class="panel-sub">最低 15 秒</span></div>
          <select class="select-input" id="sInterval">
            <option value="15">每 15 秒</option>
            <option value="30">每 30 秒</option>
            <option value="60">每 1 分钟（推荐）</option>
            <option value="300">每 5 分钟</option>
          </select>
        </div>

        <div class="setting-field">
          <div class="setting-label-row"><span>外观主题</span></div>
          <div class="seg-control" id="sThemeSeg">
            <button class="seg-btn" data-theme="system">跟随系统</button>
            <button class="seg-btn" data-theme="light">月之亮面</button>
            <button class="seg-btn" data-theme="dark">月之暗面</button>
          </div>
        </div>

        <div class="switch-row" title="半透明磨砂质感（macOS 原生 Vibrancy / Windows 亚克力模糊），Beta 功能">
          <span>macOS 毛玻璃 UI <span class="beta-tag">Beta</span></span>
          <button class="switch" id="sGlass" role="switch" aria-label="macOS 毛玻璃 UI"></button>
        </div>

        <div class="switch-row">
          <span>窗口始终置顶</span>
          <button class="switch" id="sOnTop" role="switch" aria-label="窗口始终置顶"></button>
        </div>

        <div class="switch-row" id="sDesktopWidgetRow" title="放在桌面壁纸上方、普通窗口下方，在所有桌面空间显示；位置会自动记忆">
          <div style="display:flex;flex-direction:column;gap:2px">
            <span>桌面组件模式</span>
            <span class="panel-sub" style="font-size:10.5px;font-weight:400">贴桌面显示，所有桌面空间可见</span>
          </div>
          <button class="switch" id="sDesktopWidget" role="switch" aria-label="桌面组件模式"></button>
        </div>

        <div id="sDesktopLayoutOptions" style="display:none">
          <div class="switch-row" title="松手后吸附到 8px 网格，并优先与相邻组件的边缘对齐">
            <span>拖动后自动对齐</span>
            <button class="switch" id="sDesktopAutoAlign" role="switch" aria-label="拖动后自动对齐"></button>
          </div>
        </div>

        <div class="switch-row">
          <span>超额系统通知</span>
          <button class="switch" id="sNotify" role="switch" aria-label="超额系统通知"></button>
        </div>

        <div class="switch-row" title="会话进入等待审批或等待回答状态时弹出系统通知">
          <span>等待审批提醒</span>
          <button class="switch" id="sApprovalNotify" role="switch" aria-label="等待审批提醒"></button>
        </div>

        <div class="switch-row" title="启动后自动在后台检查新版本，发现新版时弹出更新提示">
          <span>自动检查更新</span>
          <button class="switch" id="sAutoUpdate" role="switch" aria-label="自动检查更新"></button>
        </div>

        <div class="setting-field">
          <div class="setting-label-row"><span>提醒阈值</span><span class="panel-sub">达到后还会提醒一次 95%</span></div>
          <select class="select-input" id="sAlert">
            <option value="70">用量达到 70% 时提醒</option>
            <option value="80">用量达到 80% 时提醒</option>
            <option value="90">用量达到 90% 时提醒</option>
          </select>
        </div>

        <div class="setting-field">
          <div class="setting-label-row"><span>窗口不透明度</span><span class="panel-sub" id="sOpacityVal">100%</span></div>
          <input type="range" id="sOpacity" min="50" max="100" step="5" value="100" />
        </div>

        <div class="setting-field">
          <div class="setting-label-row"><span>Kimi 账号授权</span><span class="panel-sub" id="sAuthStatus">自动使用本机 OAuth 凭证</span></div>
          <div style="display:flex;gap:8px">
            <button class="small-btn primary-btn" id="sOAuthLoginBtn">OAuth 一键登录</button>
          </div>
          <div class="setting-hint">与 Kimi Code 共享登录凭证并自动刷新；未安装 Kimi CLI 也可直接在浏览器完成授权。</div>
        </div>

        <div class="setting-field">
          <div class="setting-label-row"><span>Kimi Code 数据目录</span></div>
          <input class="text-input" id="sHomeDir" placeholder="留空自动检测（~/.kimi-code 或 KIMI_CODE_HOME）" autocomplete="off" />
          <div class="setting-hint">用于读取 OAuth 登录凭证与本地会话 token 记录。</div>
        </div>

        <div class="setting-field">
          <div class="setting-label-row"><span>Kimi Code API Key（可选）</span></div>
          <input class="text-input" type="password" id="sApiKey" placeholder="留空则自动使用本机登录态" autocomplete="off" />
          <div class="setting-hint">优先使用本机 OAuth 登录并自动刷新过期 token；自定义密钥仅保存在本机设置文件中。</div>
        </div>

        <div class="switch-row">
          <div style="display:flex;flex-direction:column;gap:2px">
            <span id="swAppVer">当前版本</span>
            <span class="panel-sub" id="swUpdateStatus" style="font-size:10.5px"></span>
          </div>
          <button class="small-btn" id="swUpdateBtn">检查更新</button>
        </div>
      </div>

      <div class="sw-footer">
        <div class="sw-foot-group">
          <button class="small-btn" id="swConsoleBtn">控制台</button>
          <button class="small-btn" id="swSubBtn">订阅 / 充值</button>
        </div>
        <div class="sw-foot-group">
          <span class="sw-saved" id="swSaved">就绪</span>
          <button class="small-btn danger-btn" id="swQuitBtn" title="完全退出监控程序">退出</button>
          <button class="small-btn primary-btn" id="swCloseBtn">关闭</button>
        </div>
      </div>
    </div>
  `;

  if (isMyGo()) {
    settings = await Monitor.getSettings();
    el("sDesktopWidgetRow").style.display = (await Monitor.desktopWidgetAvailable()) ? "" : "none";
  } else {
    el("sDesktopWidgetRow").style.display = "none";
  }
  fillForm();
  if (isMyGo()) {
    el("swSaved").textContent = "自动保存已开启";
    events.settings.on((s) => {
      settings = s;
      const active = document.activeElement;
      applyLocalTheme(s.theme);
      el("sOnTop").classList.toggle("on", s.alwaysOnTop);
      el("sDesktopWidget").classList.toggle("on", s.desktopWidget);
      el<HTMLButtonElement>("sOnTop").disabled = s.desktopWidget;
      el("sOnTop").classList.toggle("disabled", s.desktopWidget);
      syncDesktopLayoutOptions();
      el("sNotify").classList.toggle("on", s.notifyEnabled);
      el("sApprovalNotify").classList.toggle("on", s.approvalNotify);
      el("sGlass").classList.toggle("on", s.glassUI);
      el("sAutoUpdate").classList.toggle("on", s.autoUpdate);
      if (active?.id !== "sInterval") el<HTMLSelectElement>("sInterval").value = String(s.intervalSec);
      if (active?.id !== "sAlert") el<HTMLSelectElement>("sAlert").value = String(s.alertPercent);
      if (active?.id !== "sOpacity") {
        el<HTMLInputElement>("sOpacity").value = String(s.opacity);
        el("sOpacityVal").textContent = `${s.opacity}%`;
      }
      if (active?.id !== "sHomeDir") el<HTMLInputElement>("sHomeDir").value = s.homeDir;
      if (active?.id !== "sApiKey") el<HTMLInputElement>("sApiKey").value = s.apiKey;
      syncThemeSeg(s.theme);
    });
  }

  el("sInterval").addEventListener("change", () => scheduleSave());
  el("sAlert").addEventListener("change", () => scheduleSave());
  el("sOnTop").addEventListener("click", () => {
    el("sOnTop").classList.toggle("on");
    scheduleSave();
  });
  el("sDesktopWidget").addEventListener("click", () => {
    const on = !el("sDesktopWidget").classList.contains("on");
    el("sDesktopWidget").classList.toggle("on", on);
    settings.desktopWidget = on;
    el<HTMLButtonElement>("sOnTop").disabled = on;
    el("sOnTop").classList.toggle("disabled", on);
    syncDesktopLayoutOptions();
    scheduleSave();
  });
  el("sDesktopAutoAlign").addEventListener("click", () => {
    settings.desktopAutoAlign = !el("sDesktopAutoAlign").classList.contains("on");
    el("sDesktopAutoAlign").classList.toggle("on", settings.desktopAutoAlign);
    scheduleSave();
  });
  el("sNotify").addEventListener("click", () => {
    el("sNotify").classList.toggle("on");
    scheduleSave();
  });
  el("sApprovalNotify").addEventListener("click", () => {
    el("sApprovalNotify").classList.toggle("on");
    scheduleSave();
  });
  el("sAutoUpdate").addEventListener("click", () => {
    el("sAutoUpdate").classList.toggle("on");
    scheduleSave();
  });
  el("sGlass").addEventListener("click", () => {
    const on = !el("sGlass").classList.contains("on");
    el("sGlass").classList.toggle("on", on);
    settings.glassUI = on;
    applyLocalTheme(settings.theme);
    scheduleSave();
  });
  document.querySelectorAll<HTMLButtonElement>("#sThemeSeg .seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      settings.theme = btn.dataset.theme || "system";
      syncThemeSeg(settings.theme);
      applyTheme(settings.theme);
      scheduleSave();
    });
  });
  el<HTMLInputElement>("sOpacity").addEventListener("input", (e) => {
    const v = Number((e.target as HTMLInputElement).value);
    el("sOpacityVal").textContent = `${v}%`;
    scheduleSave(120);
  });
  el("sOAuthLoginBtn").addEventListener("click", () => {
    if (!isMyGo()) return;
    openOAuthLoginDialog({
      onSuccess: () => {
        el("sAuthStatus").textContent = "已授权登录";
        el("sOAuthLoginBtn").textContent = "重新登录";
      },
    });
  });
  el<HTMLInputElement>("sHomeDir").addEventListener("input", () => scheduleSave(450));
  el<HTMLInputElement>("sApiKey").addEventListener("input", () => scheduleSave(450));

  el("swConsoleBtn").addEventListener("click", async () => {
    if (isMyGo()) await Monitor.openConsole();
  });
  el("swSubBtn").addEventListener("click", async () => {
    if (isMyGo()) await Monitor.openSubscription();
  });
  if (isMyGo()) {
    const st = await Monitor.getUpdateStatus();
    el("swAppVer").textContent = `版本 v${st.version}`;
    el("swUpdateStatus").textContent = st.enabled
      ? (st.availableVersion ? `发现新版本 v${st.availableVersion}` : "支持自动更新（Ed25519 签名校验）")
      : "当前为开发构建，未启用自更新";
    el("swUpdateBtn").addEventListener("click", async () => {
      el("swUpdateStatus").textContent = "正在检查更新…";
      await Monitor.checkForUpdates();
    });
  }
  el("swQuitBtn").addEventListener("click", async () => {
    if (isMyGo()) await Monitor.quitApp();
  });
  el("swCloseBtn").addEventListener("click", async () => {
    if (saveTimer) {
      clearTimeout(saveTimer);
      saveTimer = null;
      const next = buildNext();
      if (isMyGo()) await Monitor.saveSettings(next);
    }
    if (isMyGo()) await Monitor.closeSettings();
  });
}
