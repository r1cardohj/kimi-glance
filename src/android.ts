import { AndroidService } from "./mygo";
import type { AndroidWidgetConfig, AndroidWidgetInput, AndroidUpdateInfo, AndroidUpdateStatus } from "./mygo";

interface WidgetWindow {
  present?: boolean;
  usedRatio?: number;
  used?: number;
  limit?: number;
  remaining?: number;
  hasCounts?: boolean;
  resetTime?: string;
}

interface WidgetState {
  hasData?: boolean;
  stale?: boolean;
  error?: string;
  planName?: string;
  limit5h?: WidgetWindow;
  monthTotal?: WidgetWindow;
  monthCode?: WidgetWindow;
  monthKimiRatio?: number;
  sessions?: { running?: number; approval?: number; question?: number; topTitle?: string };
  lastSuccess?: number;
}

interface RemoteDevice {
  deviceId: string;
  alias: string;
  platform?: string;
  status?: string;
}

interface LoginState {
  status: string;
  message?: string;
  userCode?: string;
  verificationUrl?: string;
  accountName?: string;
  remoteDeviceAlias?: string;
}

function pct(ratio: number, decimals = 0): string {
  return `${(ratio * 100).toFixed(decimals)}%`;
}

function severity(ratio: number): string {
  return ratio >= 0.95 ? "danger" : ratio >= 0.8 ? "warn" : "";
}

function resetInfo(raw: string | undefined, longFormat = false): string {
  if (!raw) return "等待数据";
  const time = new Date(raw).getTime();
  if (Number.isNaN(time)) return "等待数据";
  const seconds = Math.round((time - Date.now()) / 1000);
  if (seconds <= 0) return "即将重置";
  const days = Math.floor(seconds / 86400);
  if (days >= 1) return `${days}天后重置`;
  const hours = Math.floor(seconds / 3600);
  const minutes = Math.floor((seconds % 3600) / 60);
  if (longFormat) return `${hours}小时${minutes}分后重置`;
  return hours > 0 ? `${hours}小时${minutes}分` : `${Math.max(1, minutes)}分钟`;
}

function compactReset(raw: string | undefined): string {
  const value = resetInfo(raw);
  if (value === "等待数据" || value === "即将重置" || value.includes("后重置")) return value;
  return `${value}后重置`;
}

function fmtClock(millis: number | undefined): string {
  if (!millis) return "--:--";
  const d = new Date(millis);
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

export async function mountAndroidCompanion(): Promise<void> {
  document.body.classList.add("android-page");
  const root = document.querySelector<HTMLDivElement>("#app")!;
  root.innerHTML = `
    <div class="android-shell">
      <header class="ac-topbar">
        <div class="ac-brand">
          <span class="brand-logo st-idle" id="acLogo">
            <svg viewBox="0 0 32 32" xmlns="http://www.w3.org/2000/svg"><rect x="0.5" y="0.5" width="31" height="31" rx="8" fill="#1783FF"/><rect x="9" y="10.5" width="5" height="8" rx="0.8" fill="#FFF"/><rect x="18" y="10.5" width="5" height="8" rx="0.8" fill="#FFF"/></svg>
            <span class="logo-badge" id="acBadge" style="display:none">0</span>
          </span>
          <div class="ac-brand-info">
            <div class="ac-brand-title-row">
              <span class="ac-brand-name">Kimi Glance</span>
              <span class="ac-plan-pill" id="acPlan">Kimi</span>
              <span class="ac-stale" id="acStale" style="display:none">缓存</span>
            </div>
            <div class="ac-brand-sub" id="acUpdated">尚未更新</div>
          </div>
        </div>
        <div class="ac-top-actions">
          <button class="ac-icon-btn" id="acRefresh" title="立即刷新" aria-label="立即刷新"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7"/></svg></button>
          <button class="ac-icon-btn" id="acExpand" title="展开详情" aria-label="展开详情"><svg class="ac-chev" width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg></button>
          <button class="ac-icon-btn" id="acSettings" title="设置" aria-label="设置"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg></button>
        </div>
      </header>

      <button type="button" class="ac-update-banner" id="acUpdateBanner" style="display:none">
        <span class="ac-update-banner-icon"><svg width="17" height="17" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3v12m-4-4 4 4 4-4M5 19h14"/></svg></span>
        <span class="ac-update-banner-text" id="acUpdateBannerText">发现新版本</span>
        <span class="ac-update-banner-cta">查看更新</span>
      </button>

      <div class="ac-error" id="acError" style="display:none"><span class="ac-error-msg" id="acErrorText"></span><button class="ac-error-btn" id="acErrorRetry">重试</button><button class="ac-error-btn" id="acErrorLogin" style="display:none">登录</button></div>

      <div class="ac-body">
        <section class="m-card ac-login-hero" id="acLoginHero">
          <div class="ac-hero-badge"><svg width="22" height="22" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 3 4.5 6v5.5c0 4.7 3.2 8 7.5 9.5 4.3-1.5 7.5-4.8 7.5-9.5V6L12 3Z"/><path d="m8.5 12 2.3 2.3 4.8-5"/></svg></div>
          <div class="ac-login-title">登录 Kimi Code</div>
          <p class="ac-hero-desc">官方 OAuth 授权登录，一次完成额度查询与官方网页会话同步，无需填写 API Key。</p>
          <button class="m-btn-primary ac-hero-btn" id="acLoginHeroBtn">OAuth 一键登录</button>
        </section>

        <section class="m-card ac-quota-card" id="acQuotaCard">
          <div class="quota-rows">
            <div class="q-col">
              <div class="q-label">5 小时</div>
              <div class="q-pct" id="ac5Pct">--</div>
              <div class="bar-track"><div class="bar-fill" id="ac5Bar"></div></div>
              <div class="q-sub" id="ac5Reset">滚动窗口</div>
            </div>
            <div class="q-col">
              <div class="q-label">月额度</div>
              <div class="q-pct" id="acMPct">--</div>
              <div class="bar-track"><div class="bar-fill month" id="acMBar"></div></div>
              <div class="q-sub" id="acMReset">共享额度</div>
            </div>
          </div>
          <div class="ac-sess-strip" id="acSessStrip">
            <span class="cs-summary muted" id="acSessSummary">云端额度</span>
            <span class="ac-sess-divider" id="acSessDivider" style="display:none">·</span>
            <span class="ac-sess-title" id="acSessTitle" style="display:none"></span>
            <span class="ac-sess-arrow">›</span>
          </div>
        </section>

        <div class="ac-details" id="acDetails" style="display:none">
          <div class="m-card ac-detail-card">
            <div class="ac-detail-head"><span>5 小时滚动额度</span><strong id="acDetail5Pct">--</strong></div>
            <div class="bar-track"><div class="bar-fill" id="acDetail5Bar"></div></div>
            <div class="ac-detail-legend"><span id="acDetail5Detail">--</span><span id="acDetail5Reset">--</span></div>
          </div>
          <div class="m-card ac-detail-card">
            <div class="ac-detail-head"><span>月度共享池拆分</span><strong id="acDetailMPct">--</strong></div>
            <div class="stack-bar"><div class="stack-code" id="acCodeBar"></div><div class="stack-kimi" id="acKimiBar"></div></div>
            <div class="ac-detail-legend">
              <span><i class="ac-dot code"></i>Code <b id="acCodeText">--</b></span>
              <span><i class="ac-dot kimi"></i>Kimi <b id="acKimiText">--</b></span>
            </div>
          </div>
        </div>

        <section class="m-card ac-remote-card">
          <div class="rc-main-row">
            <div class="rc-left">
              <div class="rc-title-row"><span class="rc-title">官方远程控制</span><span class="rc-badge" id="acRemoteBadge">OAuth 登录</span></div>
              <div class="rc-sub" id="acRemoteSub">自动发现当前账号下的在线设备</div>
            </div>
            <button class="m-btn-primary ac-open-btn" id="acOpenRemote">打开</button>
          </div>
          <button type="button" class="ac-device-trigger" id="acDeviceTrigger" style="display:none">
            <span class="ac-device-icon"><svg width="19" height="19" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/></svg></span>
            <span class="ac-device-trigger-text">
              <span class="ac-device-trigger-name" id="acDeviceTriggerName"></span>
              <span class="ac-device-trigger-sub" id="acDeviceTriggerSub"></span>
            </span>
            <span class="ac-device-chevron"><svg width="16" height="16" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg></span>
          </button>
        </section>

        <div class="ac-account-row" id="acAccountRow" style="display:none">
          <span id="acAccountName"></span>
          <button class="ac-logout-btn" id="acLogout">退出登录</button>
        </div>

        <div class="ac-footer">
          <button class="m-btn-secondary ac-pin-btn" id="acPinWidget">
            <svg width="18" height="18" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="4" width="7" height="7" rx="1.5"/><rect x="13" y="4" width="7" height="7" rx="1.5"/><rect x="4" y="13" width="7" height="7" rx="1.5"/><path d="M16.5 14v5M14 16.5h5"/></svg>
            添加到桌面小组件
          </button>
        </div>
      </div>

      <div class="ac-sheet-backdrop" id="acLoginSheet" style="display:none">
        <div class="ac-sheet">
          <div class="ac-sheet-head"><div><div class="ac-sheet-title">官方 OAuth 登录</div><div class="ac-sheet-sub">Kimi Code 设备授权（RFC 8628）</div></div><button class="ac-sheet-close" id="acCancelLogin" aria-label="取消登录">✕</button></div>
          <div class="ac-login-body">
            <div class="ac-login-status" id="acLoginStatus">正在请求设备码…</div>
            <div class="ac-user-code" id="acUserCode">----</div>
            <p class="ac-login-tip">点击下方按钮打开官方授权页，确认页面中的验证码与此处一致后授权。在浏览器点确认后直接切回本 App 即可，会自动完成登录。</p>
            <button class="m-btn-primary ac-block-btn ac-login-open" id="acOpenLoginPage" disabled>打开官方授权页</button>
            <button class="m-btn-secondary ac-retry-btn ac-login-retry" id="acRetryLogin" style="display:none">重新发起登录</button>
          </div>
        </div>
      </div>

      <div class="ac-sheet-backdrop" id="acSheet" style="display:none">
        <div class="ac-sheet">
          <div class="ac-sheet-head"><div><div class="ac-sheet-title">小组件设置</div><div class="ac-sheet-sub">桌面小组件刷新与外观偏好</div></div><button class="ac-sheet-close" id="acCloseSettings" aria-label="关闭设置">✕</button></div>
          <div class="ac-form">
            <label class="ac-field"><span>OAuth 区域</span><select class="ac-select" id="acRegion"><option value="mainland-cn">国内 kimi.com</option><option value="global">国际 kimi.ai</option></select></label>
            <div class="ac-form-grid">
              <label class="ac-field"><span>主题</span><select class="ac-select" id="acTheme"><option value="system">跟随系统</option><option value="dark">深色</option><option value="light">浅色</option></select></label>
              <label class="ac-field"><span>刷新周期</span><select class="ac-select" id="acInterval"><option value="15">15 分钟</option><option value="30">30 分钟</option><option value="60">1 小时</option><option value="180">3 小时</option></select></label>
            </div>
            <label class="ac-check"><input type="checkbox" id="acShowSessions" /> 小组件底部显示会话状态与时间</label>
            <div class="ac-update-setting-row">
              <span id="acSettingVersionText">当前版本 -</span>
              <button type="button" class="ac-setting-update-btn" id="acSettingCheckUpdate">检查更新</button>
            </div>
            <div class="ac-settings-note">更换 OAuth 区域会清除当前区域的登录凭证。Token 使用 Android Keystore 加密保存在本机。</div>
            <div class="ac-sheet-actions"><button class="m-btn-secondary" id="acCancelSettings">取消</button><button class="m-btn-primary" id="acSaveSettings">保存</button></div>
          </div>
        </div>
      </div>

      <div class="ac-sheet-backdrop" id="acDeviceSheet" style="display:none">
        <div class="ac-sheet">
          <div class="ac-sheet-head"><div><div class="ac-sheet-title">选择远程设备</div><div class="ac-sheet-sub">点选一台在线电脑，App 与小组件的「远程」入口都会打开它</div></div><button class="ac-sheet-close" id="acDeviceClose" aria-label="关闭">✕</button></div>
          <div class="ac-device-list" id="acDeviceList"></div>
        </div>
      </div>
      <div class="ac-sheet-backdrop" id="acPinSheet" style="display:none">
        <div class="ac-sheet">
          <div class="ac-sheet-head"><div><div class="ac-sheet-title">添加到桌面</div><div class="ac-sheet-sub">把小组件放到手机桌面随时查看额度</div></div><button class="ac-sheet-close" id="acPinClose" aria-label="关闭">✕</button></div>
          <div class="ac-pin-body">
            <div class="ac-pin-desc">支持一键添加的桌面会弹出系统确认框，点击「添加」即可，无需去系统设置开启权限。</div>
            <button class="m-btn-primary ac-block-btn ac-login-open" id="acPinNow">一键添加小组件</button>
            <div class="ac-pin-status" id="acPinStatus" style="display:none"></div>
            <div class="ac-pin-subhead"><b>手动添加（通用方法）</b>：如果一键添加无反应或提示不支持，按以下步骤操作：</div>
            <ol class="ac-pin-steps">
              <li>返回手机桌面，长按桌面空白处</li>
              <li>选择「小组件」或「小部件」（部分机型叫「添加小部件」）</li>
              <li>在列表中找到 <b>Kimi Glance</b>（刚安装若没看到，可先打开一次本 App）</li>
              <li>拖到桌面合适的位置松手即可</li>
            </ol>
          </div>
        </div>
      </div>
      <div class="ac-sheet-backdrop" id="acUpdateSheet" style="display:none">
        <div class="ac-sheet">
          <div class="ac-sheet-head"><div><div class="ac-sheet-title">应用更新</div><div class="ac-sheet-sub">来自 GitHub Releases 的正式签名安装包</div></div><button class="ac-sheet-close" id="acUpdateClose" aria-label="关闭更新窗口">✕</button></div>
          <div class="ac-update-body">
            <div class="ac-update-hero">
              <div class="ac-update-title-row"><span class="ac-update-title" id="acUpdateTitle">正在检查更新…</span><span class="ac-update-pill" id="acUpdatePill" style="display:none">新版</span></div>
              <div class="ac-update-sub" id="acUpdateSub"></div>
            </div>
            <div class="ac-update-notes" id="acUpdateNotes" style="display:none"></div>
            <div class="ac-update-progress-wrap" id="acUpdateProgressWrap" style="display:none">
              <div class="bar-track ac-update-track"><div class="bar-fill ac-update-bar" id="acUpdateBar"></div></div>
              <div class="ac-update-progress-text" id="acUpdateProgressText">0%</div>
            </div>
            <div class="ac-pin-status" id="acUpdateStatus" style="display:none"></div>
            <button class="m-btn-primary ac-block-btn" id="acUpdatePrimaryBtn">检查中…</button>
            <button class="m-btn-secondary ac-block-btn ac-update-later-btn" id="acUpdateLaterBtn">关闭</button>
          </div>
        </div>
      </div>
      <div class="toast" id="acToast"></div>
    </div>`;

  let config: AndroidWidgetConfig | null = null;
  let state: WidgetState = {};
  let devices: RemoteDevice[] = [];
  let detailsOpen = false;
  let refreshing = false;
  let openingRemote = false;
  let loginTimer: ReturnType<typeof setTimeout> | null = null;
  let loginWake: (() => void) | null = null;
  let loginGeneration = 0;
  let loginUrl = "";
  let toastTimer: ReturnType<typeof setTimeout> | null = null;

  const el = <T extends HTMLElement = HTMLElement>(id: string): T => document.getElementById(id) as T;
  const input = (id: string) => el<HTMLInputElement>(id);
  const select = (id: string) => el<HTMLSelectElement>(id);

  function applyTheme(theme: string) {
    const resolved = theme === "system" ? (matchMedia("(prefers-color-scheme: dark)").matches ? "dark" : "light") : theme;
    document.documentElement.dataset.colorScheme = resolved;
  }

  function toast(message: string) {
    const t = el("acToast");
    t.textContent = message;
    t.classList.add("show");
    if (toastTimer) clearTimeout(toastTimer);
    toastTimer = setTimeout(() => t.classList.remove("show"), 3000);
  }

  async function loadDevices() {
    try {
      devices = JSON.parse(await AndroidService.getAndroidDevices()) as RemoteDevice[];
    } catch {
      devices = [];
    }
  }

  function platformLabel(p?: string): string {
    const v = (p || "").toLowerCase();
    if (v.startsWith("darwin") || v.includes("mac") || v.includes("osx")) return "macOS";
    if (v.startsWith("win")) return "Windows";
    if (v.includes("linux")) return "Linux";
    if (v.includes("android")) return "Android";
    return p && p.trim() ? p : "电脑";
  }

  function renderDevices() {
    const trigger = el("acDeviceTrigger");
    trigger.style.display = config?.loggedIn && devices.length > 0 ? "flex" : "none";
    const selectedId = config?.remoteDeviceId || "";
    const current = devices.find((d) => d.deviceId === selectedId) || devices[0];
    if (current) {
      el("acDeviceTriggerName").textContent = current.alias || current.deviceId.slice(0, 8);
      el("acDeviceTriggerSub").textContent = `${platformLabel(current.platform)} · 在线` + (devices.length > 1 ? ` · 共 ${devices.length} 台可切换` : "");
    }
    const list = el("acDeviceList");
    list.innerHTML = "";
    const activeId = config?.remoteDeviceId || current?.deviceId || "";
    if (devices.length === 0) {
      const empty = document.createElement("div");
      empty.className = "ac-device-empty";
      empty.textContent = "暂未发现在线电脑，请确认电脑端已开启远程控制。";
      list.appendChild(empty);
    }
    for (const d of devices) {
      const isSel = d.deviceId === activeId;
      const row = document.createElement("button");
      row.type = "button";
      row.className = "ac-device-option" + (isSel ? " selected" : "");
      row.innerHTML = `<span class="ac-device-option-icon"><svg width="20" height="20" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="2" y="3" width="20" height="14" rx="2"/><path d="M8 21h8M12 17v4"/></svg></span><span class="ac-device-option-text"><span class="ac-device-option-name"></span><span class="ac-device-option-sub"></span></span><span class="ac-device-check">${isSel ? '<svg width="12" height="12" viewBox="0 0 24 24" fill="none" stroke="#fff" stroke-width="3.5" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6L9 17l-5-5"/></svg>' : ""}</span>`;
      row.querySelector(".ac-device-option-name")!.textContent = d.alias || d.deviceId.slice(0, 8);
      row.querySelector(".ac-device-option-sub")!.textContent = `${platformLabel(d.platform)} · 在线`;
      row.onclick = () => void chooseDevice(d.deviceId);
      list.appendChild(row);
    }
  }

  async function chooseDevice(deviceId: string) {
    if (!deviceId) return;
    if (deviceId === config?.remoteDeviceId) {
      el("acDeviceSheet").style.display = "none";
      return;
    }
    try {
      await AndroidService.selectAndroidDevice(deviceId);
      config = await AndroidService.getAndroidConfig();
      el("acDeviceSheet").style.display = "none";
      render();
      toast("远程设备已切换");
    } catch (err) {
      toast(String(err));
    }
  }

  function render() {
    const loggedIn = config?.loggedIn === true;
    if (!loggedIn) state = { hasData: false, limit5h: {}, monthTotal: {} };
    el("acLoginHero").style.display = loggedIn ? "none" : "block";
    el("acQuotaCard").style.display = loggedIn ? "block" : "none";
    el("acAccountRow").style.display = loggedIn ? "flex" : "none";
    if (!openingRemote) el("acOpenRemote").textContent = loggedIn ? "打开" : "登录";
    el("acAccountName").textContent = loggedIn ? `OAuth 已登录${config?.accountName ? " · " + config.accountName : ""}` : "";

    const five = state.limit5h || {};
    const month = state.monthTotal || {};
    const r5 = five.present ? five.usedRatio || 0 : 0;
    const rm = month.present ? month.usedRatio || 0 : 0;
    el("acPlan").textContent = state.planName || (loggedIn ? "Kimi Code" : "未登录");
    el("ac5Pct").textContent = five.present ? pct(r5) : "--";
    el("acMPct").textContent = month.present ? pct(rm) : "--";
    for (const [id, bar, ratio, monthBar] of [["ac5Pct", "ac5Bar", r5, false], ["acMPct", "acMBar", rm, true]] as const) {
      el(id).className = `q-pct ${severity(ratio)}`.trim();
      el(bar).className = `bar-fill ${monthBar ? "month" : ""} ${severity(ratio)}`.trim();
      el(bar).style.width = `${Math.max(0, Math.min(100, ratio * 100))}%`;
    }
    el("ac5Reset").textContent = compactReset(five.resetTime) === "等待数据" ? "滚动窗口" : compactReset(five.resetTime);
    el("acMReset").textContent = compactReset(month.resetTime) === "等待数据" ? "共享额度" : compactReset(month.resetTime);

    const s = state.sessions || {};
    const approval = s.approval || 0, question = s.question || 0, running = s.running || 0;
    const sum = el("acSessSummary");
    let cls = "muted", text = "云端额度已连接";
    if (!loggedIn) text = "登录后自动刷新额度";
    else if (approval > 0) { text = `待审批 ${approval}`; cls = "warn"; }
    else if (question > 0) { text = `待回答 ${question}`; cls = "question"; }
    else if (running > 0) { text = `运行中 ${running}`; cls = "running"; }
    sum.textContent = text;
    sum.className = `cs-summary ${cls}`;
    el("acSessTitle").textContent = s.topTitle || "";
    el("acSessTitle").style.display = s.topTitle ? "" : "none";
    el("acSessDivider").style.display = s.topTitle ? "" : "none";

    const badge = el("acBadge");
    const pending = approval + question;
    badge.style.display = pending > 0 ? "" : "none";
    badge.textContent = String(pending);
    el("acLogo").className = `brand-logo ${approval > 0 ? "st-approval" : question > 0 ? "st-question" : running > 0 ? "st-running" : "st-idle"}`;

    el("acStale").style.display = state.stale || state.error ? "" : "none";
    el("acError").style.display = state.error ? "flex" : "none";
    el("acErrorText").textContent = state.error || "";
    el("acErrorLogin").style.display = state.error && state.error.includes("登录") ? "" : "none";

    el("acDetail5Pct").textContent = five.present ? pct(r5, 1) : "--";
    el("acDetail5Bar").style.width = `${r5 * 100}%`;
    el("acDetail5Detail").textContent = five.hasCounts ? `已用 ${five.used} / ${five.limit}（剩余 ${five.remaining}）` : `剩余约 ${pct(1 - r5)}`;
    el("acDetail5Reset").textContent = resetInfo(five.resetTime, true);
    el("acDetailMPct").textContent = month.present ? pct(rm, 1) : "--";
    const code = state.monthCode?.present ? state.monthCode.usedRatio || rm : rm;
    const kimi = Math.max(0, state.monthKimiRatio || rm - code);
    el("acCodeBar").style.width = `${Math.min(100, code * 100)}%`;
    el("acKimiBar").style.width = `${Math.max(0, Math.min(100 - code * 100, kimi * 100))}%`;
    el("acCodeText").textContent = pct(code, 1);
    el("acKimiText").textContent = pct(kimi, 1);

    el("acRemoteBadge").textContent = devices.length > 0 ? `${devices.length} 台在线` : loggedIn ? "未发现设备" : "OAuth 登录";
    el("acRemoteSub").textContent = devices.length > 0 ? "小组件「远程」会同步打开所选电脑" : loggedIn ? "在电脑上开启远程控制后自动出现" : "一次登录同步网页版会话";
    el("acUpdated").textContent = state.lastSuccess ? `更新于 ${fmtClock(state.lastSuccess)}` : "尚未更新";
    el("acDetails").style.display = detailsOpen ? "flex" : "none";
    el("acExpand").classList.toggle("open", detailsOpen);
    renderDevices();
  }

  function renderLoginState(ls: LoginState) {
    const status = el("acLoginStatus");
    const openBtn = el<HTMLButtonElement>("acOpenLoginPage");
    el("acRetryLogin").style.display = "none";
    openBtn.disabled = true;
    loginUrl = ls.verificationUrl || loginUrl;
    if (ls.userCode) el("acUserCode").textContent = ls.userCode;
    switch (ls.status) {
      case "starting":
        status.textContent = ls.message || "正在请求官方 OAuth 设备码…";
        break;
      case "pending":
        status.textContent = "等待你在官方页面完成授权（自动轮询中）";
        openBtn.disabled = !loginUrl;
        break;
      case "authenticated":
        status.textContent = "授权成功，网页版与小组件会话已同步";
        el("acUserCode").textContent = "✓";
        break;
      case "denied":
        status.textContent = "你拒绝了本次授权请求";
        el("acRetryLogin").style.display = "";
        break;
      case "expired":
        status.textContent = "设备码已过期，请重新发起登录";
        el("acRetryLogin").style.display = "";
        break;
      case "error":
        status.textContent = ls.message || "OAuth 登录失败，请重试";
        el("acRetryLogin").style.display = "";
        break;
      default:
        status.textContent = "登录已取消";
    }
  }

  function stopLoginPoll() {
    loginGeneration++;
    if (loginTimer) clearTimeout(loginTimer);
    loginTimer = null;
    const wake = loginWake;
    loginWake = null;
    wake?.();
  }

  async function pollLoginUntilDone() {
    const generation = ++loginGeneration;
    try {
      while (generation === loginGeneration) {
        const ls = JSON.parse(await AndroidService.getAndroidLoginState()) as LoginState;
        if (generation !== loginGeneration) return;
        renderLoginState(ls);
        if (ls.status === "authenticated") {
          config = await AndroidService.getAndroidConfig();
          if (generation !== loginGeneration) return;
          await loadDevices();
          if (generation !== loginGeneration) return;
          render();
          stopLoginPoll();
          setTimeout(() => { el("acLoginSheet").style.display = "none"; }, 900);
          toast("额度同步中，可点底部「添加到桌面」放到桌面查看");
          await refresh();
          return;
        }
        if (!["pending", "starting"].includes(ls.status)) return;
        await new Promise<void>((resolve) => {
          loginWake = resolve;
          loginTimer = setTimeout(() => {
            loginTimer = null;
            if (loginWake === resolve) loginWake = null;
            resolve();
          }, 1000);
        });
      }
    } catch (err) {
      if (generation !== loginGeneration) return;
      el("acLoginStatus").textContent = String(err);
      el("acRetryLogin").style.display = "";
    } finally {
      if (generation === loginGeneration) {
        loginTimer = null;
        loginWake = null;
      }
    }
  }

  async function startOAuth() {
    stopLoginPoll();
    el("acLoginSheet").style.display = "flex";
    el("acUserCode").textContent = "----";
    loginUrl = "";
    el<HTMLButtonElement>("acOpenLoginPage").disabled = true;
    renderLoginState({ status: "starting" });
    try {
      await AndroidService.startAndroidLogin(config?.region || "mainland-cn");
      void pollLoginUntilDone();
    } catch (err) {
      renderLoginState({ status: "error", message: String(err) });
    }
  }

  function fillSettings() {
    if (!config) return;
    select("acRegion").value = config.region;
    select("acTheme").value = config.theme;
    select("acInterval").value = String(config.intervalMinutes);
    input("acShowSessions").checked = config.showSessions;
    applyTheme(config.theme);
    void AndroidService.getAndroidVersion()
      .then((v) => { el("acSettingVersionText").textContent = `当前版本 v${v}`; })
      .catch(() => { el("acSettingVersionText").textContent = "当前版本"; });
  }

  async function refresh() {
    if (refreshing || !config?.loggedIn) return;
    refreshing = true;
    el("acRefresh").classList.add("busy");
    const previous = state.lastSuccess || 0;
    try {
      await AndroidService.refreshAndroidNow();
      for (let i = 0; i < 20; i++) {
        await new Promise((resolve) => setTimeout(resolve, 500));
        state = JSON.parse(await AndroidService.getAndroidState()) as WidgetState;
        if ((state.lastSuccess || 0) !== previous) break;
      }
      await loadDevices();
      render();
    } catch (err) {
      toast(String(err));
    } finally {
      refreshing = false;
      el("acRefresh").classList.remove("busy");
    }
  }

  async function openRemote() {
    if (openingRemote) return;
    if (!config?.loggedIn) {
      await startOAuth();
      return;
    }
    openingRemote = true;
    const btn = el<HTMLButtonElement>("acOpenRemote");
    const prevText = btn.textContent || "打开";
    btn.disabled = true;
    btn.style.opacity = "0.65";
    btn.textContent = "连接中…";
    try {
      await AndroidService.openAndroidRemote("");
    } catch (err) {
      toast(String(err).replace(/^Error:\s*/, ""));
    } finally {
      openingRemote = false;
      btn.disabled = false;
      btn.style.opacity = "";
      btn.textContent = prevText;
    }
  }

  let updateInfo: AndroidUpdateInfo | null = null;
  let updateChecking = false;
  let updatePolling = false;
  let updatePrimaryMode: "download" | "install" | "recheck" | "none" = "none";

  const cleanUpdateErr = (err: unknown) => String(err).replace(/^Error:\s*/, "");
  const fmtMB = (bytes: number) => `${(bytes / (1024 * 1024)).toFixed(1)} MB`;

  function setUpdateBox(text: string, kind: "" | "ok" | "err") {
    const box = el("acUpdateStatus");
    if (!text) {
      box.style.display = "none";
      return;
    }
    box.className = `ac-pin-status${kind ? " " + kind : ""}`;
    box.style.display = "block";
    box.textContent = text;
  }

  function setUpdatePrimary(text: string, enabled: boolean, mode: typeof updatePrimaryMode) {
    const btn = el<HTMLButtonElement>("acUpdatePrimaryBtn");
    btn.textContent = text;
    btn.disabled = !enabled;
    updatePrimaryMode = mode;
  }

  function applyUpdateStatus(st: AndroidUpdateStatus) {
    const progressWrap = el("acUpdateProgressWrap");
    if (st.status === "downloading") {
      setUpdatePrimary("下载中…", false, "none");
      progressWrap.style.display = "block";
      el("acUpdateBar").style.width = `${Math.max(0, Math.min(100, st.progress))}%`;
      el("acUpdateProgressText").textContent = st.totalBytes > 0
        ? `${st.progress}% · ${fmtMB(st.downloadedBytes)} / ${fmtMB(st.totalBytes)}`
        : `${fmtMB(st.downloadedBytes)}（正在下载）`;
      setUpdateBox("", "");
    } else if (st.status === "downloaded") {
      setUpdatePrimary("立即安装", true, "install");
      progressWrap.style.display = "none";
      setUpdateBox(st.message || "安装包已下载并校验通过，点击安装后按系统提示确认即可", "ok");
    } else if (st.status === "error") {
      progressWrap.style.display = "none";
      setUpdatePrimary(updateInfo?.hasUpdate ? "重新下载" : "重新检查", true, updateInfo?.hasUpdate ? "download" : "recheck");
      setUpdateBox(st.message || "下载失败，请检查网络后重试", "err");
    }
  }

  async function pollUpdateStatus() {
    if (updatePolling) return;
    updatePolling = true;
    try {
      while (true) {
        const st = await AndroidService.getAndroidUpdateStatus();
        applyUpdateStatus(st);
        if (st.status !== "downloading") break;
        await new Promise((resolve) => setTimeout(resolve, 500));
      }
    } catch { /* sheet closed or bridge transient */ } finally {
      updatePolling = false;
    }
  }

  function renderUpdateInfo(info: AndroidUpdateInfo) {
    const bar = el("acUpdateBanner");
    if (info.hasUpdate) {
      bar.style.display = "flex";
      el("acUpdateBannerText").textContent = `发现新版本 v${info.latestVersionName}`;
    } else {
      bar.style.display = "none";
    }

    el("acUpdateTitle").textContent = info.hasUpdate ? `发现新版本 v${info.latestVersionName}` : "当前已是最新版本";
    el("acUpdatePill").style.display = info.hasUpdate ? "inline-flex" : "none";
    el("acUpdateSub").textContent = `当前版本 v${info.currentVersionName}${info.hasUpdate ? ` · 可更新到 v${info.latestVersionName}` : ""}`;
    const notes = el("acUpdateNotes");
    if (info.hasUpdate && info.notes) {
      notes.textContent = info.notes;
      notes.style.display = "block";
    } else {
      notes.style.display = "none";
    }
    el("acUpdateProgressWrap").style.display = "none";
    if (info.hasUpdate) {
      setUpdatePrimary("下载更新", true, "download");
      setUpdateBox("正式证书签名，覆盖安装不会丢失登录数据与小组件设置", "");
    } else {
      setUpdatePrimary("已是最新版本", false, "none");
      setUpdateBox("", "");
    }
  }

  async function checkAndShowUpdate() {
    if (updateChecking) return;
    updateChecking = true;
    el("acUpdateTitle").textContent = "正在检查更新…";
    el("acUpdatePill").style.display = "none";
    el("acUpdateSub").textContent = "";
    el("acUpdateNotes").style.display = "none";
    el("acUpdateProgressWrap").style.display = "none";
    setUpdateBox("", "");
    setUpdatePrimary("检查中…", false, "none");
    try {
      const info = await AndroidService.checkAndroidUpdate();
      updateInfo = info;
      renderUpdateInfo(info);
      const st = await AndroidService.getAndroidUpdateStatus();
      if (st.status === "downloading") {
        applyUpdateStatus(st);
        void pollUpdateStatus();
      } else if (st.status === "downloaded" && info.hasUpdate && st.url === info.url) {
        applyUpdateStatus(st);
      }
    } catch (err) {
      el("acUpdateTitle").textContent = "检查更新失败";
      setUpdatePrimary("重新检查", true, "recheck");
      setUpdateBox(cleanUpdateErr(err), "err");
    } finally {
      updateChecking = false;
    }
  }

  function openUpdateSheet() {
    el("acUpdateSheet").style.display = "flex";
    void checkAndShowUpdate();
  }

  async function silentCheckForUpdate() {
    if (updateChecking) return;
    try {
      const info = await AndroidService.checkAndroidUpdate();
      updateInfo = info;
      if (info.hasUpdate) {
        el("acUpdateBannerText").textContent = `发现新版本 v${info.latestVersionName}`;
        el("acUpdateBanner").style.display = "flex";
      }
    } catch { /* silent background check ignores network failures */ }
  }

  el("acUpdateBanner").onclick = () => openUpdateSheet();
  el("acSettingCheckUpdate").onclick = () => {
    el("acSheet").style.display = "none";
    openUpdateSheet();
  };
  el("acUpdateClose").onclick = () => { el("acUpdateSheet").style.display = "none"; };
  el("acUpdateLaterBtn").onclick = () => { el("acUpdateSheet").style.display = "none"; };
  el("acUpdatePrimaryBtn").onclick = async () => {
    if (updatePrimaryMode === "recheck") {
      void checkAndShowUpdate();
      return;
    }
    if (updatePrimaryMode === "download" && updateInfo) {
      try {
        setUpdatePrimary("下载中…", false, "none");
        el("acUpdateProgressWrap").style.display = "block";
        setUpdateBox("", "");
        await AndroidService.startAndroidUpdateDownload(updateInfo.url, updateInfo.sha256);
        const st = await AndroidService.getAndroidUpdateStatus();
        applyUpdateStatus(st);
        if (st.status === "downloading") void pollUpdateStatus();
      } catch (err) {
        setUpdatePrimary("重新下载", true, "download");
        setUpdateBox(cleanUpdateErr(err), "err");
      }
      return;
    }
    if (updatePrimaryMode === "install") {
      const btn = el<HTMLButtonElement>("acUpdatePrimaryBtn");
      btn.disabled = true;
      try {
        await AndroidService.installAndroidUpdate();
        btn.disabled = false;
      } catch (err) {
        btn.disabled = false;
        const msg = cleanUpdateErr(err);
        setUpdateBox(msg, msg.includes("系统设置") || msg.includes("安装未知应用") ? "" : "err");
      }
    }
  };

  el("acLoginHeroBtn").onclick = () => void startOAuth();
  el("acErrorLogin").onclick = () => void startOAuth();
  el("acErrorRetry").onclick = () => void refresh();
  el("acRefresh").onclick = () => void refresh();
  el("acExpand").onclick = () => { detailsOpen = !detailsOpen; render(); };
  el("acSettings").onclick = () => { fillSettings(); el("acSheet").style.display = "flex"; };
  el("acCloseSettings").onclick = () => { el("acSheet").style.display = "none"; };
  el("acCancelSettings").onclick = () => { el("acSheet").style.display = "none"; };
  select("acTheme").onchange = () => applyTheme(select("acTheme").value);
  el("acOpenRemote").onclick = () => void openRemote();
  el("acSessStrip").onclick = () => void openRemote();
  el("acDeviceTrigger").onclick = () => {
    renderDevices();
    el("acDeviceSheet").style.display = "flex";
  };
  el("acDeviceClose").onclick = () => { el("acDeviceSheet").style.display = "none"; };
  el("acOpenLoginPage").onclick = async () => {
    if (!loginUrl) return;
    try { await AndroidService.openAndroidLoginPage(loginUrl); } catch (err) { toast(String(err)); }
  };
  el("acRetryLogin").onclick = () => void startOAuth();
  el("acCancelLogin").onclick = async () => {
    stopLoginPoll();
    el("acLoginSheet").style.display = "none";
    try { await AndroidService.cancelAndroidLogin(); } catch { /* ignore */ }
  };
  el("acLogout").onclick = async () => {
    try {
      await AndroidService.logoutAndroid();
      config = await AndroidService.getAndroidConfig();
      state = JSON.parse(await AndroidService.getAndroidState()) as WidgetState;
      devices = [];
      render();
      toast("已退出 OAuth 登录并清除本地 Token");
    } catch (err) { toast(String(err)); }
  };
  el("acPinWidget").onclick = () => {
    el("acPinStatus").style.display = "none";
    el("acPinSheet").style.display = "flex";
  };
  el("acPinClose").onclick = () => { el("acPinSheet").style.display = "none"; };
  el("acPinNow").onclick = async () => {
    const btn = el<HTMLButtonElement>("acPinNow");
    const status = el("acPinStatus");
    btn.disabled = true;
    try {
      await AndroidService.pinAndroidWidget();
      status.className = "ac-pin-status ok";
      status.textContent = "已发起添加请求：请查看弹出的系统确认框并点击「添加」（部分桌面会直接放到桌面，无需确认）。若桌面没反应，请按下方手动步骤添加。";
    } catch (err) {
      status.className = "ac-pin-status err";
      status.textContent = `一键添加未完成：${String(err).replace(/^Error:\s*/, "")}。请按下方手动步骤添加到桌面。`;
    } finally {
      status.style.display = "block";
      btn.disabled = false;
    }
  };
  el("acSaveSettings").onclick = async () => {
    if (!config) return;
    const regionChanged = select("acRegion").value !== config.region;
    const payload: AndroidWidgetInput = {
      region: select("acRegion").value,
      theme: select("acTheme").value,
      intervalMinutes: Number(select("acInterval").value),
      showSessions: input("acShowSessions").checked,
      remoteDeviceId: config.remoteDeviceId,
    };
    try {
      config = await AndroidService.saveAndroidConfig(payload);
      applyTheme(config.theme);
      el("acSheet").style.display = "none";
      render();
      toast("设置已保存");
      if (regionChanged) {
        state = JSON.parse(await AndroidService.getAndroidState()) as WidgetState;
        render();
        await startOAuth();
      } else if (config.loggedIn) await refresh();
    } catch (err) { toast(String(err)); }
  };

  try {
    config = await AndroidService.getAndroidConfig();
    applyTheme(config.theme);
    state = JSON.parse(await AndroidService.getAndroidState()) as WidgetState;
    await loadDevices();
    render();
    setInterval(() => {
      if (!document.hidden) {
        void AndroidService.getAndroidState().then((raw) => { state = JSON.parse(raw) as WidgetState; render(); }).catch(() => {});
      }
    }, 8000);
    document.addEventListener("visibilitychange", () => {
      if (document.hidden) return;
      void (async () => {
        try {
          config = await AndroidService.getAndroidConfig();
          state = JSON.parse(await AndroidService.getAndroidState()) as WidgetState;
          await loadDevices();
          render();
        } catch { /* ignore transient refresh errors */ }
      })();
    });
    if (!config.loggedIn) await startOAuth();
    setTimeout(() => { void silentCheckForUpdate(); }, 3000);
  } catch (err) {
    el("acError").style.display = "flex";
    el("acErrorText").textContent = String(err);
  }
}
