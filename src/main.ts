import { mountSettingsWindow } from "./settings-window";
import { mountInteractWindow } from "./interact-window";
import { isMyGo } from "mygo-runtime";
import { Monitor, events } from "./mygo";
import type { LocalUsage, QuotaSnapshot, QuotaWindow, RemoteControlStatus, SessionOverview, Settings, TokenUsage } from "./mygo";
import { icons } from "./icons";
import { mountAndroidCompanion } from "./android";
import { openOAuthLoginDialog } from "./oauth-login";
import "./android.css";

type IconName = keyof typeof icons;

function iconSvg(name: IconName, size = 15): string {
  const raw: string = icons[name];
  return raw.replace("<svg", `<svg style="width:${size}px;height:${size}px;display:block"`);
}

const viewMode = new URLSearchParams(location.search).get("view");
if (/Android/.test(navigator.userAgent)) {
  void mountAndroidCompanion();
} else if (viewMode === "settings") {
  void mountSettingsWindow();
} else if (viewMode === "interact") {
  void mountInteractWindow();
} else {
const app = document.querySelector<HTMLDivElement>("#app")!;
app.innerHTML = `
  <div class="card" id="card">
    <header class="header" id="dragHeader">
      <span class="brand-logo st-idle" id="brandLogo">
        <svg viewBox="0 0 32 32" xmlns="http://www.w3.org/2000/svg">
          <rect x="0.5" y="0.5" width="31" height="31" rx="8" fill="#1783FF" />
          <g class="cl-eyes">
            <rect x="9" y="10.5" width="5" height="8" rx="0.8" fill="#FFFFFF" />
            <rect x="18" y="10.5" width="5" height="8" rx="0.8" fill="#FFFFFF" />
          </g>
        </svg>
        <span class="logo-badge" id="headerLogoBadge" style="display:none">1</span>
      </span>
      <span class="app-title" style="display:none">Kimi Glance</span>
      <span class="plan-badge" id="planBadge" title="套餐等级">Kimi</span>
      <div class="header-spacer"></div>
      <button class="icon-btn active" id="pinBtn" title="窗口置顶">${iconSvg("tabler-map-pin", 15)}</button>
      <button class="icon-btn" id="refreshBtn" title="立即刷新 (R)">${iconSvg("tabler-refresh", 15)}</button>
      <button class="icon-btn rc-hdr-btn" id="rcHeaderBtn" title="远程控制状态读取中…"><svg width="15" height="15" viewBox="0 0 24 24" fill="none" xmlns="http://www.w3.org/2000/svg" style="width:15px;height:15px;display:block"><rect x="3" y="4" width="18" height="12" rx="2.4" stroke="currentColor" stroke-width="1.8"/><path d="M8.5 20h7M12 16v4" stroke="currentColor" stroke-width="1.8" stroke-linecap="round"/><path d="M8.8 9.4a4.6 4.6 0 0 1 6.4 0M10.4 11.1a2.3 2.3 0 0 1 3.2 0" stroke="currentColor" stroke-width="1.6" stroke-linecap="round"/><circle cx="12" cy="12.6" r="0.9" fill="currentColor"/></svg></button>
      <button class="icon-btn" id="expandBtn" title="展开详情">${iconSvg("kimi-chevron-down", 16)}</button>
      <button class="icon-btn" id="closeBtn" title="隐藏到系统托盘">${iconSvg("kimi-close", 14)}</button>
    </header>

    <div class="body-wrap">
      <div id="mainView" style="display:flex;flex-direction:column;flex:1;min-height:0">
        <div class="quota-rows" id="compactRows">
          <div class="q-col" id="col5">
            <div class="q-row-head">
              <span class="q-label">5小时<span class="q-alert-dot" id="c5Dot" style="display:none"></span></span>
              <span class="q-pct" id="c5Pct">--%</span>
            </div>
            <div class="bar-track"><div class="bar-fill" id="c5Bar" style="width:0%"></div></div>
            <div class="q-sub" id="c5Reset">--</div>
          </div>
          <div class="q-col" id="colM">
            <div class="q-row-head">
              <span class="q-label">月额度</span>
              <span class="q-pct" id="cMPct">--%</span>
            </div>
            <div class="bar-track"><div class="bar-fill month" id="cMBar" style="width:0%"></div></div>
            <div class="q-sub" id="cMReset">--</div>
          </div>
        </div>

        <div class="compact-sess-strip" id="compactSessStrip">
          <span class="cs-summary" id="csSummary">读取会话…</span>
          <span class="cs-divider" id="csDivider" style="display:none">·</span>
          <span class="cs-top-title" id="csTopTitle"></span>
          <span class="cs-idle-stats" id="csIdleStats" style="display:none">
            <span class="cs-stat"><em>24h消耗</em><b id="csTok24">--</b></span>
            <span class="cs-stat"><em>缓存命中</em><b id="csCache24">--</b></span>
          </span>
          <span class="cs-arrow">›</span>
        </div>

        <div class="error-box" id="compactError">
          <div id="compactErrorText" style="display:-webkit-box;-webkit-line-clamp:1;-webkit-box-orient:vertical;overflow:hidden"></div>
          <div class="error-actions">
            <button class="small-btn primary-btn" id="errorLoginBtn" style="display:none">一键登录</button>
            <button class="small-btn primary-btn" id="retryBtn">重试</button>
            <button class="small-btn" id="errorSettingsBtn">打开设置</button>
          </div>
        </div>

        <div class="expanded-body" id="expandedBody">
          <div class="notice-banner" id="noticeBanner"></div>

          <div class="panel-card" id="sessionsPanel">
            <div class="panel-head">
              <span class="panel-title">活跃会话</span>
              <span class="panel-sub" id="sessSummary">读取中…</span>
            </div>
            <div class="sess-list" id="sessList"></div>
            <div class="trend-empty" id="sessEmpty" style="display:none;padding:4px 0">暂无运行中或最近 30 分钟活跃的会话</div>
          </div>

          <div class="panel-card" id="rcPanel">
            <div class="rc-main-row">
              <div class="rc-left">
                <div class="rc-title-row"><span class="panel-title">远程控制</span><span class="rc-badge" id="rcBadge">读取中…</span></div>
                <div class="rc-sub" id="rcSub">正在读取本机隧道状态</div>
              </div>
              <button class="switch rc-switch" id="rcSwitch" role="switch" aria-label="远程控制开关"></button>
            </div>
            <div class="rc-links" id="rcLinks" style="display:none">
              <button class="small-btn" id="rcCopyBtn">复制链接</button>
              <button class="small-btn" id="rcOpenBtn">打开网页</button>
              <span class="rc-link-tip">需同账号登录</span>
            </div>
          </div>

          <div class="panel-card">
            <div class="panel-head">
              <span class="panel-title">5 小时滚动额度</span>
              <span class="month-pct" id="e5Pct">--%</span>
            </div>
            <div class="bar-track"><div class="bar-fill" id="e5Bar" style="width:0%"></div></div>
            <div class="legend-row">
              <span id="e5Detail">--</span>
              <span id="e5Reset">--</span>
            </div>
            <div class="forecast-box" id="forecastBox">
              <div class="fc-head"><span class="fc-title">燃尽预测</span><span class="fc-badge" id="fcBadge">采样中</span></div>
              <div class="fc-main" id="fcMain">正在学习消耗速度…</div>
              <div class="fc-sub" id="fcSub">--</div>
            </div>
          </div>

          <div class="panel-card">
            <div class="panel-head">
              <span class="panel-title">月度总额度（共享池）</span>
              <span class="month-pct" id="eMPct">--%</span>
            </div>
            <div class="stack-bar">
              <div class="stack-code" id="eMCodeBar" style="width:0%"></div>
              <div class="stack-kimi" id="eMKimiBar" style="width:0%"></div>
            </div>
            <div class="legend-row">
              <span class="legend-items">
                <span><i class="legend-dot code"></i>Code <b id="eMCodeText">--</b></span>
                <span><i class="legend-dot kimi"></i>Kimi <b id="eMKimiText">--</b></span>
              </span>
              <span id="eMReset">--</span>
            </div>
            <div id="e7Wrap" style="display:none;margin-top:9px;padding-top:8px;border-top:1px solid var(--color-subtle)">
              <div class="q-row-head" style="margin-bottom:4px">
                <span class="q-label">7 天额度（旧版窗口）</span>
                <span class="q-value-group"><span class="q-reset" id="e7Reset"></span><span class="q-pct" id="e7Pct" style="font-size:12px"></span></span>
              </div>
              <div class="bar-track"><div class="bar-fill" id="e7Bar" style="width:0%"></div></div>
            </div>
          </div>

          <div class="panel-card" id="extraCard" style="display:none">
            <div class="panel-head">
              <span class="panel-title">加量包 Extra Usage</span>
              <button class="text-link" id="openSubBtn">充值 / 管理</button>
            </div>
            <div class="extra-grid">
              <div class="stat-box">
                <div class="stat-label">剩余余额</div>
                <div class="stat-value" id="extraBalance">--</div>
              </div>
              <div class="stat-box">
                <div class="stat-label">本月已用</div>
                <div class="stat-value" id="extraUsed">--</div>
              </div>
              <div class="stat-box">
                <div class="stat-label">月度上限</div>
                <div class="stat-value" id="extraLimit">--</div>
              </div>
            </div>
            <div id="extraBarWrap" style="display:none;margin-top:7px">
              <div class="bar-track"><div class="bar-fill" id="extraBar" style="width:0%"></div></div>
            </div>
          </div>

          <div class="panel-card">
            <div class="panel-head">
              <span class="panel-title">${iconSvg("kimi-histogram", 13)} 本地 Token 用量</span>
              <span class="panel-sub" id="localSub">来自本机会话记录</span>
            </div>
            <div class="stat-grid-3">
              <div class="stat-box">
                <div class="stat-label">今日 Token</div>
                <div class="stat-value" id="todayTokens">--</div>
                <div class="stat-sub" id="todayReqs">-- 次请求</div>
              </div>
              <div class="stat-box">
                <div class="stat-label">近 7 天 Token</div>
                <div class="stat-value" id="weekTokens">--</div>
                <div class="stat-sub" id="weekCache">缓存 --</div>
              </div>
              <div class="stat-box">
                <div class="stat-label">活跃会话</div>
                <div class="stat-value" id="activeSessions">0</div>
                <div class="stat-sub">近 15 分钟</div>
              </div>
            </div>
            <div class="daily-chart" id="dailyChart"></div>
          </div>

          <div class="panel-card">
            <div class="panel-head">
              <span class="panel-title">模型用量</span>
              <span class="panel-sub">近 7 天</span>
            </div>
            <div id="modelList"></div>
          </div>

          <div class="panel-card">
            <div class="panel-head">
              <span class="panel-title">项目分布</span>
              <span class="panel-sub">近 7 天</span>
            </div>
            <div id="projectList"></div>
          </div>

          <div class="panel-card">
            <div class="panel-head">
              <span class="panel-title">额度趋势</span>
              <span class="panel-sub" id="trendDelta">近 24 小时</span>
            </div>
            <div id="trendBox"></div>
          </div>
        </div>
      </div>

    </div>
    <div class="toast" id="toast"></div>
  </div>
`;

function el<T extends HTMLElement = HTMLElement>(id: string): T {
  return document.getElementById(id) as T;
}

const ui = {
  planBadge: el("planBadge"),
  pinBtn: el<HTMLButtonElement>("pinBtn"),
  refreshBtn: el<HTMLButtonElement>("refreshBtn"),
  rcHeaderBtn: el<HTMLButtonElement>("rcHeaderBtn"),
  expandBtn: el<HTMLButtonElement>("expandBtn"),
  closeBtn: el<HTMLButtonElement>("closeBtn"),
  compactRows: el("compactRows"),
  compactError: el("compactError"),
  compactErrorText: el("compactErrorText"),
  c5Pct: el("c5Pct"),
  c5Bar: el("c5Bar"),
  c5Reset: el("c5Reset"),
  cMPct: el("cMPct"),
  cMBar: el("cMBar"),
  cMReset: el("cMReset"),
  noticeBanner: el("noticeBanner"),
  e5Pct: el("e5Pct"),
  e5Bar: el("e5Bar"),
  e5Detail: el("e5Detail"),
  e5Reset: el("e5Reset"),
  rcBadge: el("rcBadge"),
  rcSub: el("rcSub"),
  rcSwitch: el("rcSwitch"),
  rcLinks: el("rcLinks"),
  sessList: el("sessList"),
  sessSummary: el("sessSummary"),
  sessEmpty: el("sessEmpty"),
  compactSessStrip: el("compactSessStrip"),
  brandLogo: el("brandLogo"),
  headerLogoBadge: el("headerLogoBadge"),
  csSummary: el("csSummary"),
  csDivider: el("csDivider"),
  csTopTitle: el("csTopTitle"),
  csIdleStats: el("csIdleStats"),
  csTok24: el("csTok24"),
  csCache24: el("csCache24"),
  forecastBox: el("forecastBox"),
  fcBadge: el("fcBadge"),
  fcMain: el("fcMain"),
  fcSub: el("fcSub"),
  c5Dot: el("c5Dot"),
  eMPct: el("eMPct"),
  eMCodeBar: el("eMCodeBar"),
  eMKimiBar: el("eMKimiBar"),
  eMCodeText: el("eMCodeText"),
  eMKimiText: el("eMKimiText"),
  eMReset: el("eMReset"),
  e7Wrap: el("e7Wrap"),
  e7Pct: el("e7Pct"),
  e7Bar: el("e7Bar"),
  e7Reset: el("e7Reset"),
  extraCard: el("extraCard"),
  extraBalance: el("extraBalance"),
  extraUsed: el("extraUsed"),
  extraLimit: el("extraLimit"),
  extraBarWrap: el("extraBarWrap"),
  extraBar: el("extraBar"),
  localSub: el("localSub"),
  todayTokens: el("todayTokens"),
  todayReqs: el("todayReqs"),
  weekTokens: el("weekTokens"),
  weekCache: el("weekCache"),
  activeSessions: el("activeSessions"),
  dailyChart: el("dailyChart"),
  modelList: el("modelList"),
  projectList: el("projectList"),
  trendDelta: el("trendDelta"),
  trendBox: el("trendBox"),
  toast: el("toast"),
};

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
let snapshot: QuotaSnapshot | null = null;
let sessionsState: SessionOverview | null = null;
let rcState: RemoteControlStatus | null = null;
let rcBusy = false;
let loading = false;
let toastTimer: ReturnType<typeof setTimeout> | null = null;

function applyTheme(theme: string) {
  document.documentElement.dataset.colorScheme = theme;
}

function showToast(msg: string) {
  ui.toast.textContent = msg;
  ui.toast.classList.add("show");
  if (toastTimer) clearTimeout(toastTimer);
  toastTimer = setTimeout(() => ui.toast.classList.remove("show"), 2000);
}

function fmtTokens(n: number): string {
  if (!Number.isFinite(n) || n <= 0) return "0";
  if (n >= 1e9) return `${(n / 1e9).toFixed(2)}B`;
  if (n >= 1e6) return `${(n / 1e6).toFixed(n >= 1e7 ? 1 : 2)}M`;
  if (n >= 1e3) return `${(n / 1e3).toFixed(n >= 1e5 ? 0 : 1)}K`;
  return String(Math.round(n));
}

function fmtMoney(cents: number, currency: string): string {
  const val = (cents / 100).toFixed(2);
  if (currency === "CNY") return `¥${val}`;
  if (currency === "USD") return `$${val}`;
  return `${val} ${currency || ""}`.trim();
}

function fmtPct(ratio: number, decimals = 0): string {
  return `${(ratio * 100).toFixed(decimals)}%`;
}

function barClass(ratio: number, base = ""): string {
  const extra = ratio >= 0.95 ? "danger" : ratio >= 0.8 ? "warn" : "";
  return `bar-fill ${base} ${extra}`.trim();
}

function severityClass(ratio: number): string {
  return ratio >= 0.95 ? "q-pct danger" : ratio >= 0.8 ? "q-pct warn" : "q-pct";
}

function resetInfo(resetTime: string, now: number): string {
  if (!resetTime) return "";
  const t = new Date(resetTime).getTime();
  if (Number.isNaN(t)) return "";
  const diff = Math.max(0, t - now);
  const sec = Math.floor(diff / 1000);
  const day = Math.floor(sec / 86400);
  const hour = Math.floor((sec % 86400) / 3600);
  const min = Math.floor((sec % 3600) / 60);
  if (sec === 0) return "即将重置";
  if (day >= 1) return `${day}天${hour}小时后重置`;
  if (hour >= 1) return `${hour}小时${min}分后重置`;
  if (min >= 1) return `${min}分${sec % 60}秒后重置`;
  return `${sec}秒后重置`;
}

function resetDateShort(resetTime: string): string {
  if (!resetTime) return "";
  const d = new Date(resetTime);
  if (Number.isNaN(d.getTime())) return "";
  return `${d.getMonth() + 1}月${d.getDate()}日 ${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}重置`;
}

function shortModel(model: string): string {
  const parts = model.split("/");
  return parts[parts.length - 1] || model;
}

function fmtClock(iso: string): string {
  if (!iso) return "--";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "--";
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}:${String(d.getSeconds()).padStart(2, "0")}`;
}

function applyWindowClass() {
  const expanded = settings.expanded;
  document.body.classList.toggle("is-expanded", expanded);
  document.body.classList.toggle("glass-ui", settings.glassUI);
  ui.expandBtn.innerHTML = iconSvg(expanded ? "kimi-chevron-up" : "kimi-chevron-down", 16);
  ui.expandBtn.title = expanded ? "收起为悬浮条" : "展开详情";
  ui.pinBtn.classList.toggle("active", settings.alwaysOnTop && !settings.desktopWidget);
  ui.pinBtn.title = settings.desktopWidget
    ? "桌面组件模式已开启，置顶暂时关闭"
    : settings.alwaysOnTop ? "取消窗口置顶" : "窗口置顶";
}

async function toggleAlwaysOnTop() {
  if (settings.desktopWidget) {
    showToast("桌面组件模式下置顶暂时关闭，可在托盘菜单或设置中退出该模式");
    return;
  }
  const next = !settings.alwaysOnTop;
  if (isMyGo()) {
    try {
      settings = await Monitor.saveSettings({ ...settings, alwaysOnTop: next });
    } catch (err) {
      showToast(`切换置顶失败: ${String(err)}`);
      return;
    }
  } else {
    settings.alwaysOnTop = next;
  }
  applyWindowClass();
  showToast(next ? "已开启窗口置顶" : "已取消窗口置顶");
}

async function toggleExpanded(force?: boolean) {
  const next = force !== undefined ? force : !settings.expanded;
  if (next === settings.expanded) return;
  if (isMyGo()) {
    try {
      settings = await Monitor.setExpanded(next);
    } catch (err) {
      showToast(`切换窗口失败: ${String(err)}`);
      return;
    }
  } else {
    settings.expanded = next;
  }
  applyWindowClass();
  renderSnapshot();
  if (next) {
    requestAnimationFrame(() => {
      el("expandedBody").scrollTop = 0;
    });
  }
}

async function doRefresh() {
  if (loading) return;
  loading = true;
  ui.refreshBtn.classList.add("spinning");
  try {
    snapshot = isMyGo() ? await Monitor.refresh() : demoSnapshot();
    renderSnapshot();
  } catch (err) {
    showToast(`刷新失败: ${String(err)}`);
  } finally {
    loading = false;
    ui.refreshBtn.classList.remove("spinning");
      renderClockOnly();
  }
}


function fmtDurCn(totalSec: number): string {
  const sec = Math.max(0, Math.round(totalSec));
  if (sec < 60) return "不到 1 分钟";
  const h = Math.floor(sec / 3600);
  const m = Math.round((sec % 3600) / 60);
  if (h <= 0) return `${m}分钟`;
  if (m === 0) return `${h}小时`;
  return `${h}小时${m}分钟`;
}

function fmtHHMM(iso: string): string {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "--:--";
  return `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
}

function renderForecast() {
  const dot = ui.c5Dot;
  if (!snapshot || !snapshot.hasData || !snapshot.forecast) {
    ui.fcBadge.textContent = "等待数据";
    ui.fcBadge.className = "fc-badge";
    ui.fcMain.className = "fc-main";
    ui.fcMain.textContent = "等待首次额度数据…";
    ui.fcSub.textContent = "获得当前窗口用量后计算消耗速率";
    dot.style.display = "none";
    return;
  }
  const f = snapshot.forecast;
  const now = Date.now();
  const rate = f.ratePctPerHour.toFixed(1);
  const resetInSec = snapshot.limit5h.resetTime
    ? Math.max(0, Math.round((new Date(snapshot.limit5h.resetTime).getTime() - now) / 1000))
    : 0;
  const exhaustInSec = f.exhaustAt ? Math.max(0, Math.round((new Date(f.exhaustAt).getTime() - now) / 1000)) : 0;

  dot.style.display = "none";
  dot.removeAttribute("title");
  dot.className = "q-alert-dot";
  ui.fcMain.className = "fc-main";
  ui.forecastBox.title = `样本：${f.sampleCount} 个点（近 ${f.sampleMinutes} 分钟）\n速率：+${f.ratePctPerHour.toFixed(2)}%/小时\n预计重置时用量：${(f.projectedAtReset * 100).toFixed(1)}%`;

  switch (f.status) {
    case "willExhaust": {
      const aheadSec = Math.max(0, resetInSec - exhaustInSec);
      ui.fcBadge.textContent = "将提前耗尽";
      ui.fcBadge.className = "fc-badge fc-willExhaust";
      ui.fcMain.classList.add("danger");
      ui.fcMain.textContent = exhaustInSec > 0 ? `预计${fmtDurCn(exhaustInSec)}后耗尽（约 ${fmtHHMM(f.exhaustAt)}）` : "额度即将耗尽";
      ui.fcSub.textContent = `比重置提前${fmtDurCn(aheadSec)} · 速度 +${rate}%/小时`;
      dot.style.display = "inline-block";
      dot.className = "q-alert-dot danger";
      dot.title = `5 小时额度预计提前耗尽（约 ${fmtHHMM(f.exhaustAt)}）`;
      break;
    }
    case "tight": {
      const pct = Math.min(99, Math.round(f.projectedAtReset * 100));
      ui.fcBadge.textContent = "接近上限";
      ui.fcBadge.className = "fc-badge fc-tight";
      ui.fcMain.classList.add("warn");
      ui.fcMain.textContent = f.projectedAtReset >= 0.99 ? "重置时可能逼近 100%" : `重置时预计用到约 ${pct}%`;
      ui.fcSub.textContent = `速度 +${rate}%/小时 · 本窗口接近用满`;
      dot.style.display = "inline-block";
      dot.className = "q-alert-dot warn";
      dot.title = `5 小时额度接近用满（重置时预计 ~${pct}%）`;
      break;
    }
    case "safe": {
      ui.fcBadge.textContent = "重置前充足";
      ui.fcBadge.className = "fc-badge fc-safe";
      ui.fcMain.textContent = `按当前速度，重置时约用至 ${Math.min(99, Math.round(f.projectedAtReset * 100))}%`;
      ui.fcSub.textContent = `速度 +${rate}%/小时 · 近 ${f.sampleMinutes} 分钟样本`;
      break;
    }
    case "idle": {
      ui.fcBadge.textContent = "低速消耗";
      ui.fcBadge.className = "fc-badge fc-idle";
      ui.fcMain.textContent = "当前消耗很慢，本窗口额度充足";
      ui.fcSub.textContent = `近 ${f.sampleMinutes} 分钟平均速度 +${rate}%/小时`;
      break;
    }
    case "exhausted": {
      ui.fcBadge.textContent = "已打满";
      ui.fcBadge.className = "fc-badge fc-exhausted";
      ui.fcMain.classList.add("danger");
      ui.fcMain.textContent = "本窗口 5 小时额度已用满";
      ui.fcSub.textContent = `${resetInfo(snapshot.limit5h.resetTime, now) || "等待窗口重置"}（开启加量包时可自动切换）`;
      dot.style.display = "inline-block";
      dot.className = "q-alert-dot danger";
      dot.title = "5 小时额度已用满，等待重置";
      break;
    }
    case "collecting":
      ui.fcBadge.textContent = "采样中";
      ui.fcBadge.className = "fc-badge fc-collecting";
      ui.fcMain.textContent = "正在学习本窗口的消耗速度…";
      ui.fcSub.textContent = `已积累约 ${Math.max(0, f.sampleMinutes)} 分钟，满 4 分钟样本后给出预测`;
      break;
    default:
      ui.fcBadge.textContent = "暂无法预测";
      ui.fcBadge.className = "fc-badge";
      ui.fcMain.textContent = "缺少本窗口重置时间或有效样本";
      ui.fcSub.textContent = "保持自动刷新以积累数据";
  }
}

function renderClockOnly() {
  const now = Date.now();
  if (!snapshot) return;
  if (snapshot.limit5h.present) {
    ui.c5Reset.textContent = resetInfo(snapshot.limit5h.resetTime, now);
    ui.e5Reset.textContent = resetInfo(snapshot.limit5h.resetTime, now);
    const d = snapshot.limit5h.hasCounts ? `已用 ${snapshot.limit5h.used} / ${snapshot.limit5h.limit}（剩余 ${snapshot.limit5h.remaining}）` : `已用 ${(snapshot.limit5h.usedRatio * 100).toFixed(1)}%`;
    el("col5").title = `5 小时滚动额度：${d}
${resetDateShort(snapshot.limit5h.resetTime) || resetInfo(snapshot.limit5h.resetTime, now)}（点击展开详情）`;
  }
  if (snapshot.monthTotal.present) {
    const mt = new Date(snapshot.monthTotal.resetTime);
    let shortM = resetInfo(snapshot.monthTotal.resetTime, now);
    if (!Number.isNaN(mt.getTime()) && mt.getTime() - now >= 86400_000) {
      shortM = `${Math.floor((mt.getTime() - now) / 86400_000)}天后重置`;
    }
    ui.cMReset.textContent = shortM;
    ui.eMReset.textContent = resetInfo(snapshot.monthTotal.resetTime, now);
    el("colM").title = `月度总额度（共享池）：已用 ${(snapshot.monthTotal.usedRatio * 100).toFixed(1)}%，Code 占 ${(snapshot.monthCode.usedRatio * 100).toFixed(1)}%
${resetDateShort(snapshot.monthTotal.resetTime)}`;
  }
  document.querySelectorAll<HTMLElement>("[data-sess-ts]").forEach((elSpan) => {
    const ts = Number(elSpan.dataset.sessTs);
    if (ts) elSpan.textContent = relTimeCn(ts, Date.now());
  });
  renderForecast();
}

function renderBar(pctEl: HTMLElement, barEl: HTMLElement, w: QuotaWindow, barBase = "") {
  if (!w.present) {
    pctEl.textContent = "无数据";
    pctEl.className = "q-pct";
    barEl.style.width = "0%";
    barEl.className = `bar-fill ${barBase}`.trim();
    return;
  }
  pctEl.textContent = fmtPct(w.usedRatio);
  pctEl.className = severityClass(w.usedRatio);
  barEl.style.width = `${Math.min(100, Math.max(0, w.usedRatio * 100))}%`;
  barEl.className = barClass(w.usedRatio, barBase);
}

function renderSnapshot() {
  const s = snapshot;
  applyWindowClass();

  if (!s || (!s.hasData && !s.error)) {
    ui.compactRows.style.display = "";
    ui.compactError.classList.remove("show");
    ui.planBadge.textContent = "连接中";
    return;
  }

  ui.planBadge.textContent = s.planName || "Kimi Code";
  ui.planBadge.title = `${s.nickname ? s.nickname + " · " : ""}套餐：${s.planName || "Kimi Code"}`;

  if (!s.hasData) {
    ui.compactRows.style.display = "none";
    ui.compactError.classList.add("show");
    ui.compactErrorText.textContent = s.error || "获取额度失败";
    const needsLogin = !!s.needsLogin || s.error.includes("登录") || s.error.includes("凭证");
    el("errorLoginBtn").style.display = needsLogin ? "" : "none";
    el("retryBtn").classList.toggle("primary-btn", !needsLogin);
      return;
  }

  ui.compactRows.style.display = settings.expanded ? "none" : "";
  ui.compactError.classList.remove("show");

  renderBar(ui.c5Pct, ui.c5Bar, s.limit5h);
  renderBar(ui.cMPct, ui.cMBar, s.monthTotal, "month");

  // Expanded 5h card
  if (s.limit5h.present) {
    ui.e5Pct.textContent = fmtPct(s.limit5h.usedRatio, 1);
    ui.e5Pct.className = `month-pct ${s.limit5h.usedRatio >= 0.95 ? "q-pct danger" : s.limit5h.usedRatio >= 0.8 ? "q-pct warn" : ""}`.trim();
    ui.e5Bar.style.width = `${Math.min(100, s.limit5h.usedRatio * 100)}%`;
    ui.e5Bar.className = barClass(s.limit5h.usedRatio);
    ui.e5Detail.textContent = s.limit5h.hasCounts
      ? `已用 ${s.limit5h.used} / ${s.limit5h.limit}（剩余 ${s.limit5h.remaining}）`
      : `剩余额度约 ${fmtPct(1 - s.limit5h.usedRatio)}`;
  } else {
    ui.e5Pct.textContent = "未提供";
    ui.e5Detail.textContent = "当前账号未返回 5 小时窗口";
    ui.e5Bar.style.width = "0%";
  }

  // Expanded monthly stacked breakdown (Code + Kimi share of the same pool)
  const mt = s.monthTotal.usedRatio;
  const codeRatio = s.monthCode.present ? s.monthCode.usedRatio : mt;
  const kimiRatio = Math.max(0, s.monthKimiRatio);
  ui.eMPct.textContent = s.monthTotal.present ? fmtPct(mt, 1) : "--";
  const codeW = Math.min(100, codeRatio * 100);
  const kimiW = Math.min(100 - codeW, kimiRatio * 100);
  ui.eMCodeBar.style.width = `${Math.max(0, codeW)}%`;
  ui.eMKimiBar.style.width = `${Math.max(0, kimiW)}%`;
  ui.eMCodeText.textContent = fmtPct(codeRatio, 1);
  ui.eMKimiText.textContent = fmtPct(kimiRatio, 1);
  ui.eMCodeBar.parentElement!.title = `本月共享池：Code 占 ${fmtPct(codeRatio, 2)}，Kimi 网页/App 占 ${fmtPct(kimiRatio, 2)}（两者相加为月度总用量）`;

  if (s.limit7d.present) {
    ui.e7Wrap.style.display = "";
    ui.e7Pct.textContent = fmtPct(s.limit7d.usedRatio, 1);
    ui.e7Bar.style.width = `${Math.min(100, s.limit7d.usedRatio * 100)}%`;
    ui.e7Bar.className = barClass(s.limit7d.usedRatio);
    ui.e7Reset.textContent = resetInfo(s.limit7d.resetTime, Date.now());
  } else {
    ui.e7Wrap.style.display = "none";
  }

  // Extra Usage wallet
  if (s.extra.present) {
    ui.extraCard.style.display = "";
    ui.extraBalance.textContent = fmtMoney(s.extra.balanceCents, s.extra.currency);
    ui.extraUsed.textContent = fmtMoney(s.extra.monthlyUsedCents, s.extra.currency);
    ui.extraLimit.textContent = s.extra.monthlyLimitEnabled ? fmtMoney(s.extra.monthlyLimitCents, s.extra.currency) : "无上限";
    if (s.extra.monthlyLimitEnabled && s.extra.monthlyLimitCents > 0) {
      const r = s.extra.monthlyUsedCents / s.extra.monthlyLimitCents;
      ui.extraBarWrap.style.display = "";
      ui.extraBar.style.width = `${Math.min(100, r * 100)}%`;
      ui.extraBar.className = barClass(r);
    } else {
      ui.extraBarWrap.style.display = "none";
    }
  } else {
    ui.extraCard.style.display = "none";
  }

  renderLocal(s.local);
  renderTrend(s.history);

  if (s.notices.length > 0 && settings.expanded) {
    ui.noticeBanner.textContent = "提醒：" + s.notices.join("；");
    ui.noticeBanner.classList.add("show");
  } else {
    ui.noticeBanner.classList.remove("show");
  }

  ui.planBadge.classList.toggle("stale", !s.ok);
  ui.planBadge.title = s.ok
    ? `${s.nickname ? s.nickname + " · " : ""}套餐：${s.planName || "Kimi Code"}`
    : `刷新异常（当前显示上次成功数据）\n${s.error}`;

  renderClockOnly();
}

function relTimeCn(ts: number, now: number): string {
  if (!ts) return "";
  const diff = Math.max(0, now - ts);
  if (diff < 60_000) return "刚刚";
  const m = Math.floor(diff / 60_000);
  if (m < 60) return `${m}分钟前`;
  const h = Math.floor(m / 60);
  if (h < 24) return `${h}小时前`;
  const d = new Date(ts);
  return `${d.getMonth() + 1}/${d.getDate()}`;
}

function renderSessions() {
  const ov = sessionsState;
  if (!ov) {
    ui.sessSummary.textContent = "读取中…";
    ui.brandLogo.className = "brand-logo st-idle";
    ui.headerLogoBadge.style.display = "none";
    ui.csSummary.style.display = "";
    ui.csSummary.className = "cs-summary muted";
    ui.csSummary.textContent = "读取会话…";
    ui.csDivider.style.display = "none";
    ui.csTopTitle.style.display = "none";
    ui.csIdleStats.style.display = "none";
    return;
  }

  let logoCls = "brand-logo st-idle";
  let sumCls = "cs-summary muted";
  let sumText = "暂无运行会话";
  let topItem: SessionOverview["items"][number] | undefined;
  if (ov.approvalCount > 0) {
    logoCls = "brand-logo st-approval";
    sumCls = "cs-summary warn";
    sumText = `待审批 ${ov.approvalCount}`;
    topItem = ov.items.find((x) => x.status === "approval");
  } else if (ov.questionCount > 0) {
    logoCls = "brand-logo st-question";
    sumCls = "cs-summary question";
    sumText = `待回答 ${ov.questionCount}`;
    topItem = ov.items.find((x) => x.status === "question");
  } else if (ov.runningCount > 0) {
    logoCls = "brand-logo st-running";
    sumCls = "cs-summary running";
    sumText = `运行中 ${ov.runningCount}`;
    topItem = ov.items.find((x) => x.status === "running");
  }

  ui.brandLogo.className = logoCls;
  if (ov.approvalCount > 0) {
    ui.headerLogoBadge.style.display = "flex";
    ui.headerLogoBadge.textContent = ov.approvalCount > 99 ? "99+" : String(ov.approvalCount);
  } else {
    ui.headerLogoBadge.style.display = "none";
  }
  const hasActive = ov.approvalCount > 0 || ov.questionCount > 0 || ov.runningCount > 0;
  if (hasActive) {
    ui.csIdleStats.style.display = "none";
    ui.csSummary.style.display = "";
    ui.csSummary.className = sumCls;
    ui.csSummary.textContent = sumText;
    if (topItem) {
      ui.csDivider.style.display = "inline";
      ui.csTopTitle.textContent = topItem.title;
      ui.csTopTitle.style.display = "";
    } else {
      ui.csDivider.style.display = "none";
      ui.csTopTitle.textContent = "";
      ui.csTopTitle.style.display = "none";
    }

    const tips = ov.items.slice(0, 4).map((x) => `[${x.statusText}] ${x.title}${x.detail ? " — " + x.detail : ""}`);
    const canHandle = pendingActionItems().length > 0;
    ui.compactSessStrip.classList.toggle("can-handle", canHandle);
    ui.compactSessStrip.title = (canHandle ? "点击在卡片内直接审批 / 回答\n" : "") + tips.join("\n") + (ov.openCount > tips.length ? "\n…（点击展开查看全部）" : "\n点击展开查看详情");
  } else {
    ui.compactSessStrip.classList.remove("can-handle");
    ui.csSummary.style.display = "none";
    ui.csDivider.style.display = "none";
    ui.csTopTitle.style.display = "none";
    ui.csIdleStats.style.display = "flex";
    renderIdleStripStats();
  }

  ui.sessEmpty.style.display = ov.items.length === 0 ? "block" : "none";
  ui.sessList.style.display = ov.items.length === 0 ? "none" : "flex";

  const prevScroll = ui.sessList.scrollTop;
  ui.sessList.innerHTML = ov.items
    .map((it) => {
      const sub = [it.project, it.detail].filter(Boolean).join(" · ");
      const subCls = it.status === "approval" ? "sess-row-sub approval-sub" : "sess-row-sub";
      const canAct = (it.status === "approval" || it.status === "question") && !!it.pending;
      return `<div class="sess-row${canAct ? " actionable" : ""}" data-sess-id="${escapeHtml(it.id)}">
        <div class="sess-row-top">
          <span class="sess-badge st-${it.status}"><i></i>${escapeHtml(it.statusText)}</span>
          <span class="sess-title">${escapeHtml(it.title)}</span>
          ${canAct ? `<button class="sess-quick-btn" type="button">${it.status === "approval" ? "审批" : "回答"}</button>` : ""}
          <span class="sess-time" data-sess-ts="${it.updatedAt}">${relTimeCn(it.updatedAt, Date.now())}</span>
        </div>
        <div class="${subCls}">${escapeHtml(sub)}</div>
      </div>`;
    })
    .join("");
  ui.sessList.querySelectorAll<HTMLElement>(".sess-row").forEach((row) => {
    const item = ov.items.find((x) => x.id === row.dataset.sessId);
    if (!item) return;
    row.title = `${item.title}\n目录：${item.cwd}\n状态：${item.statusText} — ${item.detail}`;
    if ((item.status === "approval" || item.status === "question") && item.pending) {
      row.addEventListener("click", (e) => {
        e.stopPropagation();
        if (isMyGo()) void Monitor.openInteractDialog(item.id);
      });
    }
  });
  ui.sessList.scrollTop = prevScroll;
}

function pendingActionItems(): SessionOverview["items"] {
  if (!sessionsState) return [];
  return sessionsState.items.filter((x) => (x.status === "approval" || x.status === "question") && x.pending);
}

function fmtLastRemote(iso: string): string {
  if (!iso) return "";
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return "";
  const now = Date.now();
  const sameDay = d.toDateString() === new Date(now).toDateString();
  const hm = `${String(d.getHours()).padStart(2, "0")}:${String(d.getMinutes()).padStart(2, "0")}`;
  return sameDay ? `今天 ${hm}` : `${d.getMonth() + 1}月${d.getDate()}日 ${hm}`;
}

function rcIsActive(st: RemoteControlStatus | null): boolean {
  if (!st) return false;
  return st.state === "on" || st.state === "starting";
}


function renderRcHeaderButton(st: RemoteControlStatus | null) {
  const btn = ui.rcHeaderBtn;
  btn.className = "icon-btn rc-hdr-btn";
  if (!st) {
    btn.title = "远程控制状态读取中…";
    return;
  }
  if (rcBusy || st.state === "starting" || st.state === "stopping") {
    btn.classList.add("rc-starting");
    btn.title = st.state === "stopping" ? "远程控制：正在关闭…" : "远程控制：正在启动…";
    return;
  }
  if (st.source === "lock-file") {
    btn.classList.add("rc-on");
    btn.title = `远程控制：由外部进程 (PID ${st.ownerPid}) 运行（点击查看详情）`;
    return;
  }
  if (!st.available) {
    btn.classList.add("rc-dim");
    btn.title = "远程控制：未检测到 Kimi 本地服务（打开 Kimi Code Desktop 后可一键开关）";
    return;
  }
  if (st.error || st.conflictPid > 0) {
    btn.classList.add("rc-err");
    btn.title = st.conflictPid > 0 ? `远程控制：与进程 PID ${st.conflictPid} 冲突` : `远程控制异常：${st.error}`;
    return;
  }
  if (st.state === "on" || st.enabled) {
    btn.classList.add("rc-on");
    btn.title = `远程控制：已开启（点击关闭）· ${st.deviceName || "本机"}`;
  } else {
    btn.title = "远程控制：已关闭（点击开启）";
  }
}

function renderRemoteControl() {
  const st = rcState;
  const sw = ui.rcSwitch;
  const b = ui.rcBadge;
  const sub = ui.rcSub;
  const panel = el("rcPanel");
  sw.className = "switch rc-switch";
  b.className = "rc-badge";

  renderRcHeaderButton(st);
  if (!st) {
    b.textContent = "读取中…";
    sub.textContent = "正在读取本机隧道状态";
    ui.rcLinks.style.display = "none";
    return;
  }

  sw.classList.toggle("on", st.enabled || rcIsActive(st));

  let interactive = st.available && !rcBusy && st.state !== "starting" && st.state !== "stopping";
  if (!interactive) sw.classList.add("disabled");
  if (rcBusy || st.state === "starting" || st.state === "stopping") sw.classList.add("busy");

  if (st.source === "lock-file") {
    b.textContent = "外部运行中";
    b.classList.add("rc-neutral");
    sub.textContent = `由外部进程 PID ${st.ownerPid} 托管，请在原客户端关闭`;
  } else if (!st.available) {
    b.textContent = "服务未连接";
    b.classList.add("rc-muted");
    sub.textContent = "打开 Kimi Code Desktop 后可在此一键开关";
  } else if (st.conflictPid > 0) {
    b.textContent = "实例冲突";
    b.classList.add("rc-err");
    sub.textContent = `与已有进程 PID ${st.conflictPid} 冲突，请先关闭原实例`;
  } else if (st.error) {
    b.textContent = "状态异常";
    b.classList.add("rc-err");
    sub.textContent = st.error;
  } else if (st.state === "on") {
    b.textContent = "已开启";
    b.classList.add("rc-on");
    const dev = st.deviceName || "本机";
    const last = fmtLastRemote(st.lastRemoteAccessAt);
    sub.textContent = last ? `${dev} · 上次远程 ${last}` : `${dev} · 中转在线，可被远程接入`;
  } else if (st.state === "starting") {
    b.textContent = "启动中…";
    b.classList.add("rc-starting");
    sub.textContent = "正在连接 Kimi 中转服务…";
  } else if (st.state === "stopping") {
    b.textContent = "关闭中…";
    b.classList.add("rc-muted");
    sub.textContent = "正在断开远程隧道…";
  } else {
    b.textContent = "已关闭";
    b.classList.add("rc-muted");
    sub.textContent = "远程访问已关闭";
  }

  if (rcBusy) {
    sub.textContent = "正在切换远程控制状态，请稍候…";
  }

  const showLinks = st.url !== "" && (st.state === "on" || st.source === "lock-file");
  ui.rcLinks.style.display = showLinks ? "flex" : "none";

  const devInfo = st.deviceCount > 0 ? `${st.deviceCount}/${st.maxDevices || "?"} 台已登记` : "";
  const tipLines = [
    `状态：${st.state}${st.enabled ? "（已启用）" : ""}`,
    st.deviceName ? `本机设备名：${st.deviceName}` : "",
    st.url ? `远程地址：${st.url}` : "",
    devInfo ? `账号设备数：${devInfo}` : "",
    st.lastRemoteAccessAt ? `上次远程访问：${st.lastRemoteAccessAt}` : "",
    st.source === "lock-file" ? "提示：未连上本地控制接口，当前为只读状态" : "",
  ].filter(Boolean);
  panel.title = tipLines.join("\n");
}

async function toggleRemoteControl() {
  const st = rcState;
  if (!st || !st.available) {
    if (st && st.source === "lock-file") {
      showToast(`远程控制由外部进程 (PID ${st.ownerPid}) 托管，请在原客户端中关闭`);
    } else {
      showToast("未检测到可控制的 Kimi 本地服务，请先打开 Kimi Code Desktop");
    }
    return;
  }
  if (rcBusy || st.state === "starting" || st.state === "stopping") return;

  const target = !rcIsActive(st) && !st.enabled;
  rcBusy = true;
  renderRemoteControl();
  try {
    if (isMyGo()) {
      rcState = await Monitor.setRemoteControl(target);
    } else {
      rcState = { ...st, enabled: target, state: target ? "on" : "off" };
    }
  } catch (err) {
    showToast(String(err).replace(/^(Error|CallError):\s*/, ""));
    if (isMyGo()) {
      try { rcState = await Monitor.getRemoteControl(); } catch { /* ignore */ }
    }
  } finally {
    rcBusy = false;
    renderRemoteControl();
  }
}

async function copyRemoteURL() {
  const u = rcState?.url;
  if (!u) return;
  try {
    await navigator.clipboard.writeText(u);
  } catch {
    const ta = document.createElement("textarea");
    ta.value = u;
    document.body.appendChild(ta);
    ta.select();
    document.execCommand("copy");
    ta.remove();
  }
  showToast("已复制远程链接，请勿分享给他人");
}

function renderIdleStripStats() {
  const local = snapshot?.local;
  if (!local || local.last24h.requests === 0) {
    ui.csIdleStats.style.display = "none";
    ui.csSummary.style.display = "";
    ui.csSummary.className = "cs-summary muted";
    ui.csSummary.textContent = "暂无运行会话";
    ui.compactSessStrip.title = "暂无运行会话（点击展开查看会话详情）";
    return;
  }
  const u24 = local.last24h;
  ui.csTok24.textContent = fmtTokens(u24.totalTokens);
  ui.csCache24.textContent = fmtPct(local.last24hCacheHitRate);
  ui.compactSessStrip.title = [
    `近 24 小时消耗：${u24.totalTokens.toLocaleString()} tokens`,
    `输入（未命中）${u24.inputOther.toLocaleString()} · 输出 ${u24.output.toLocaleString()} · 缓存读取 ${u24.cacheRead.toLocaleString()} · 缓存写入 ${u24.cacheCreation.toLocaleString()}`,
    `缓存命中率：${fmtPct(local.last24hCacheHitRate)}（近 7 天 ${fmtPct(local.weekCacheHitRate)}）`,
    `24 小时请求 ${u24.requests.toLocaleString()} 次 · 今日累计 ${fmtTokens(local.today.totalTokens)}`,
    "点击展开查看会话详情",
  ].join("\n");
}

function renderLocal(local: LocalUsage) {
  if (ui.csIdleStats.style.display !== "none") renderIdleStripStats();
  ui.todayTokens.textContent = fmtTokens(local.today.totalTokens);
  ui.todayTokens.title = local.today.totalTokens.toLocaleString();
  ui.todayReqs.textContent = `${local.today.requests.toLocaleString()} 次请求`;
  ui.weekTokens.textContent = fmtTokens(local.week.totalTokens);
  ui.weekTokens.title = `输入 ${local.week.inputOther.toLocaleString()} · 输出 ${local.week.output.toLocaleString()} · 缓存读取 ${local.week.cacheRead.toLocaleString()}`;
  ui.weekCache.textContent = `缓存命中 ${fmtPct(local.weekCacheHitRate)}`;
  ui.activeSessions.textContent = String(local.activeSessions);
  ui.localSub.textContent = local.scannedAt ? `扫描 ${fmtClock(local.scannedAt)}` : "本机会话记录";

  const maxTokens = Math.max(1, ...local.daily.map((d) => d.totalTokens));
  ui.dailyChart.innerHTML = local.daily
    .map((d, i) => {
      const cacheH = (d.cacheRead / maxTokens) * 100;
      const nonCacheH = (Math.max(0, d.totalTokens - d.cacheRead) / maxTokens) * 100;
      const dateObj = new Date(`${d.date}T00:00:00`);
      const label = i === 0 || i === 5 || i === 10 || i === 13 ? `${dateObj.getMonth() + 1}/${dateObj.getDate()}` : "";
      const tip = `${d.date}
总 Token：${d.totalTokens.toLocaleString()}
缓存读取：${d.cacheRead.toLocaleString()}
请求数：${d.requests}`;
      return `<div class="day-col" title="${tip}">
        <div class="day-bar-wrap">
          <div class="day-bar-cache" style="height:${cacheH.toFixed(2)}%"></div>
          <div class="day-bar-noncache" style="height:${nonCacheH.toFixed(2)}%"></div>
        </div>
        <span class="day-label">${label}</span>
      </div>`;
    })
    .join("");

  const modelsMax = Math.max(1, ...local.models.map((m) => m.usage.totalTokens));
  ui.modelList.innerHTML =
    local.models.length > 0
      ? local.models
          .slice(0, 5)
          .map((m) => {
            const w = Math.max(2, (m.usage.totalTokens / modelsMax) * 100);
            const tip = `${m.model}\nToken：${m.usage.totalTokens.toLocaleString()}\n请求：${m.usage.requests}`;
            return `<div class="bar-row" title="${escapeHtml(tip)}">
              <div class="bar-row-fill" style="width:${w}%"></div>
              <div class="bar-row-content"><span class="bar-row-name">${escapeHtml(shortModel(m.model))}</span><span class="bar-row-val">${fmtTokens(m.usage.totalTokens)}</span></div>
            </div>`;
          })
          .join("")
      : `<div class="trend-empty">近 7 天暂无模型调用记录</div>`;

  const projMax = Math.max(1, ...local.projects.map((p) => p.usage.totalTokens));
  ui.projectList.innerHTML =
    local.projects.length > 0
      ? local.projects
          .map((p) => {
            const w = Math.max(2, (p.usage.totalTokens / projMax) * 100);
            const tip = `${p.path || p.project}\nToken：${p.usage.totalTokens.toLocaleString()}\n请求：${p.usage.requests}`;
            return `<div class="bar-row" title="${escapeHtml(tip)}">
              <div class="bar-row-fill" style="width:${w}%"></div>
              <div class="bar-row-content"><span class="bar-row-name">${escapeHtml(p.project)}</span><span class="bar-row-val">${fmtTokens(p.usage.totalTokens)}</span></div>
            </div>`;
          })
          .join("")
      : `<div class="trend-empty">近 7 天暂无项目用量记录</div>`;
}

function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);
}

function renderTrend(points: { time: number; ratio5h: number; ratioMonth: number }[]) {
  const cutoff = Date.now() - 24 * 3600 * 1000;
  const pts = points.filter((p) => p.time >= cutoff);
  if (pts.length < 2) {
    ui.trendBox.innerHTML = `<div class="trend-empty">持续监控后将在这里绘制近 24 小时额度曲线（当前 ${pts.length} 个采样点）</div>`;
    ui.trendDelta.textContent = "近 24 小时";
    return;
  }
  const W = 320;
  const H = 40;
  const t0 = pts[0]!.time;
  const t1 = Math.max(t0 + 1, pts[pts.length - 1]!.time);
  const x = (t: number) => 2 + ((t - t0) / (t1 - t0)) * (W - 4);
  const y = (r: number) => H - 3 - Math.min(1, Math.max(0, r)) * (H - 6);
  const line5 = pts.map((p) => `${x(p.time).toFixed(1)},${y(p.ratio5h).toFixed(1)}`).join(" ");
  const lineM = pts.map((p) => `${x(p.time).toFixed(1)},${y(p.ratioMonth).toFixed(1)}`).join(" ");
  const first = pts[0]!;
  const last = pts[pts.length - 1]!;
  ui.trendDelta.textContent = `5h ${(last.ratio5h - first.ratio5h >= 0 ? "+" : "") + ((last.ratio5h - first.ratio5h) * 100).toFixed(1)}%`;
  ui.trendBox.innerHTML = `
    <svg class="trend-svg" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">
      <line x1="0" x2="${W}" y1="${H - 3}" y2="${H - 3}" stroke="var(--color-line)" stroke-width="1" />
      <polyline points="${lineM}" fill="none" stroke="#3fb950" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" />
      <polyline points="${line5}" fill="none" stroke="var(--color-accent)" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" />
    </svg>
    <div class="legend-row" style="margin-top:2px">
      <span class="legend-items">
        <span><i class="legend-dot code"></i>5 小时（当前 ${fmtPct(last.ratio5h, 1)}）</span>
        <span><i class="legend-dot" style="background:#3fb950"></i>月度（当前 ${fmtPct(last.ratioMonth, 1)}）</span>
      </span>
    </div>`;
}

// Wire static UI events once.
el("dragHeader").addEventListener("dblclick", (e) => {
  if ((e.target as HTMLElement).closest("button")) return;
  void toggleExpanded();
});
ui.expandBtn.addEventListener("click", () => void toggleExpanded());
ui.compactRows.title = "点击展开详情"; ui.compactRows.addEventListener("click", () => void toggleExpanded(true));
ui.compactSessStrip.addEventListener("click", async () => {
  if (pendingActionItems().length > 0) {
    if (isMyGo()) await Monitor.openInteractDialog("");
    return;
  }
  if (!settings.expanded) await toggleExpanded(true);
  el("expandedBody").scrollTop = 0;
});
ui.brandLogo.style.cursor = "pointer";
ui.brandLogo.addEventListener("click", () => {
  if (pendingActionItems().length > 0 && isMyGo()) void Monitor.openInteractDialog("");
});
ui.rcSwitch.addEventListener("click", () => void toggleRemoteControl());
ui.rcHeaderBtn.addEventListener("click", () => void toggleRemoteControl());
el("rcCopyBtn").addEventListener("click", () => void copyRemoteURL());
el("rcOpenBtn").addEventListener("click", async () => {
  if (isMyGo()) await Monitor.openRemoteControlURL();
});
ui.refreshBtn.addEventListener("click", () => void doRefresh());
ui.pinBtn.addEventListener("click", () => void toggleAlwaysOnTop());
el("retryBtn").addEventListener("click", () => void doRefresh());
el("errorSettingsBtn").addEventListener("click", () => {
  if (isMyGo()) void Monitor.openSettings();
});
el("errorLoginBtn").addEventListener("click", () => {
  if (!isMyGo()) return;
  void (async () => {
    if (!settings.expanded) {
      try { settings = await Monitor.setExpanded(true); } catch { /* keep current size */ }
    }
    openOAuthLoginDialog({
      onSuccess: async () => {
        await doRefresh().catch(() => {});
      },
    });
  })();
});
ui.closeBtn.addEventListener("click", async () => {
  if (isMyGo()) await Monitor.hideWindow();
});
el("openSubBtn").addEventListener("click", async () => {
  if (isMyGo()) await Monitor.openSubscription();
  else showToast("请在桌面应用中打开订阅页面");
});
document.addEventListener("keydown", (e) => {
  const tag = (e.target as HTMLElement)?.tagName;
  const typing = tag === "INPUT" || tag === "SELECT";
  if (e.key === "Escape") {
    if (settings.expanded) {
      void toggleExpanded(false);
    }
  } else if (!typing && (e.key === "r" || e.key === "R")) {
    void doRefresh();
  }
});

function emptyTokenUsage(): TokenUsage {
  return { requests: 0, inputOther: 0, output: 0, cacheRead: 0, cacheCreation: 0, totalTokens: 0 };
}

function demoSnapshot(): QuotaSnapshot {
  const now = Date.now();
  const mkWin = (ratio: number, resetOffsetMs = 0, counts?: [number, number]): QuotaWindow => ({
    present: true,
    usedRatio: ratio,
    used: counts?.[0] ?? 0,
    limit: counts?.[1] ?? 0,
    remaining: counts ? counts[1] - counts[0] : 0,
    hasCounts: !!counts,
    resetTime: new Date(now + resetOffsetMs).toISOString(),
  });
  const hist = Array.from({ length: 20 }, (_, i) => ({
    time: now - (19 - i) * 3600_000,
    ratio5h: 0.03 + (i % 6) * 0.018,
    ratioMonth: 0.085 + i * 0.0008,
  }));
  const local: LocalUsage = {
    today: { requests: 42, inputOther: 520000, output: 68000, cacheRead: 910000, cacheCreation: 0, totalTokens: 1498000 },
    week: { requests: 380, inputOther: 3200000, output: 410000, cacheRead: 6800000, cacheCreation: 0, totalTokens: 10410000 },
    last24h: { requests: 68, inputOther: 860000, output: 112000, cacheRead: 2100000, cacheCreation: 0, totalTokens: 3072000 },
    month: emptyTokenUsage(),
    all: emptyTokenUsage(),
    weekCacheHitRate: 0.68,
    todayCacheHitRate: 0.64,
    last24hCacheHitRate: 0.71,
    activeSessions: 3,
    models: [
      { model: "kimi-code/k3", usage: { requests: 210, inputOther: 1800000, output: 240000, cacheRead: 4100000, cacheCreation: 0, totalTokens: 6140000 } },
      { model: "kimi-code/k3.2-flash", usage: { requests: 120, inputOther: 900000, output: 110000, cacheRead: 2100000, cacheCreation: 0, totalTokens: 3110000 } },
      { model: "kimi-code/kimi-for-coding", usage: { requests: 50, inputOther: 500000, output: 60000, cacheRead: 600000, cacheCreation: 0, totalTokens: 1160000 } },
    ],
    projects: [
      { project: "kimi-glance", path: "H:/kimiwa", usage: { requests: 180, inputOther: 1500000, output: 190000, cacheRead: 3200000, cacheCreation: 0, totalTokens: 4890000 } },
      { project: "agent-tools", path: "H:/agent-tools", usage: { requests: 140, inputOther: 1200000, output: 150000, cacheRead: 2600000, cacheCreation: 0, totalTokens: 3950000 } },
    ],
    daily: Array.from({ length: 14 }, (_, i) => ({
      date: new Date(now - (13 - i) * 86400_000).toISOString().slice(0, 10),
      totalTokens: (i + 2) * 650000,
      cacheRead: (i + 2) * 380000,
      requests: 20 + i * 3,
    })),
    scannedFiles: 156,
    scannedAt: new Date(now).toISOString(),
  };
  return {
    hasData: true,
    ok: true,
    fetchedAt: new Date(now).toISOString(),
    nextPollAt: new Date(now + 45000).toISOString(),
    error: "",
    needsLogin: false,
    profileError: "",
    planName: "Allegretto",
    nickname: "Preview",
    region: "mainland-cn",
    limit5h: mkWin(0.05, 3 * 3600_000 + 12 * 60_000, [5, 100]),
    limit7d: { ...mkWin(0), present: false },
    monthTotal: mkWin(0.0999, 24 * 86400_000),
    monthCode: mkWin(0.0999, 24 * 86400_000),
    monthKimiRatio: 0,
    extra: {
      present: true,
      balanceCents: 6250,
      totalCents: 7500,
      currency: "CNY",
      monthlyUsedCents: 250,
      monthlyLimitCents: 10000,
      monthlyLimitEnabled: true,
      status: "STATUS_ACTIVE",
    },
    local,
    history: hist,
    notices: [],
    forecast: {
      status: "safe",
      ratePctPerHour: 6.2,
      projectedAtReset: 0.38,
      exhaustAt: new Date(now + 11 * 3600_000).toISOString(),
      timeToExhaustSec: 39600,
      sampleCount: 28,
      sampleMinutes: 27,
    },
  };
}

async function boot() {
  applyTheme(settings.theme);
  if (isMyGo()) {
    settings = await Monitor.getSettings();
    applyTheme(settings.theme);
    events.settings.on((s) => {
      settings = s;
      applyTheme(s.theme);
      applyWindowClass();
    });
    events.snapshot.on((s) => {
      snapshot = s;
      renderSnapshot();
    });
    events.remoteControl.on((st) => {
      rcState = st;
      renderRemoteControl();
    });
    events.sessions.on((ov) => {
      sessionsState = ov;
      renderSessions();
    });
    snapshot = await Monitor.getSnapshot();
    sessionsState = await Monitor.getSessions();
    renderSessions();
    rcState = await Monitor.getRemoteControl();
    renderRemoteControl();
    applyWindowClass();
    renderSnapshot();
  } else {
    settings.expanded = new URLSearchParams(location.search).get("expanded") === "1";
    snapshot = demoSnapshot();
    applyWindowClass();
    renderSnapshot();
  }
  setInterval(renderClockOnly, 1000);
}

void boot();

}
