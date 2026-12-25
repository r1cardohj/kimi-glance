import { isMyGo } from "mygo-runtime";
import { Monitor, events } from "./mygo";
import type { DesktopLoginState } from "./mygo";

export interface OAuthLoginDialogOptions {
  region?: string;
  onSuccess?: () => void | Promise<void>;
}

let closeActiveDialog: (() => void) | null = null;
let cancelChain: Promise<unknown> = Promise.resolve();

export function openOAuthLoginDialog(options: OAuthLoginDialogOptions = {}): void {
  if (!isMyGo()) return;
  closeActiveDialog?.();

  let region = options.region === "global" ? "global" : options.region === "mainland-cn" ? "mainland-cn" : "";
  let currentState: DesktopLoginState = { status: "starting", userCode: "", verificationUrl: "", message: "正在准备…", region, expiresIn: 0 };
  let closed = false;
  let succeeded = false;
  let closeTimer: ReturnType<typeof setTimeout> | null = null;
  let unsub: (() => void) | null = null;

  const overlay = document.createElement("div");
  overlay.className = "ol-backdrop";
  overlay.innerHTML = `
    <div class="ol-card" role="dialog" aria-modal="true" aria-labelledby="olTitle">
      <div class="ol-head">
        <div>
          <div class="ol-title" id="olTitle">登录 Kimi Code</div>
          <div class="ol-sub">官方 OAuth 设备授权，无需命令行 /login，未安装 Kimi CLI 也可使用</div>
        </div>
        <button type="button" class="ol-close" id="olClose" title="关闭" aria-label="关闭">✕</button>
      </div>
      <div class="seg-control ol-region-seg" id="olRegionSeg">
        <button type="button" class="seg-btn" data-region="mainland-cn">国内版 · kimi.com</button>
        <button type="button" class="seg-btn" data-region="global">国际版 · kimi.ai</button>
      </div>
      <div class="ol-status" id="olStatus"></div>
      <div class="ol-code-box" id="olCodeBox" style="display:none">
        <div class="ol-code-label">请确认浏览器中的验证码与此一致</div>
        <div class="ol-code" id="olCode"></div>
      </div>
      <div class="ol-actions">
        <button type="button" class="small-btn" id="olCancelBtn">取消</button>
        <button type="button" class="small-btn" id="olRetryBtn" style="display:none">重新发起登录</button>
        <button type="button" class="small-btn primary-btn" id="olOpenBtn" disabled>打开官方授权页</button>
      </div>
    </div>
  `;
  document.body.appendChild(overlay);

  const q = <T extends HTMLElement = HTMLElement>(id: string) => overlay.querySelector<T>(`#${id}`)!;

  const cleanup = (cancelFlow: boolean) => {
    if (closed) return;
    closed = true;
    if (closeTimer) clearTimeout(closeTimer);
    if (cancelFlow && (currentState.status === "starting" || currentState.status === "pending")) {
      cancelChain = Promise.all([cancelChain, Monitor.cancelDesktopLogin().catch(() => {})]);
    }
    try { unsub?.(); } catch { /* ignore */ }
    document.removeEventListener("keydown", onKeyDown, true);
    overlay.remove();
    if (closeActiveDialog === closeFn) closeActiveDialog = null;
  };

  const closeFn = (cancelFlow = true) => cleanup(cancelFlow);

  const startLogin = (targetRegion: string) => {
    if (closeTimer) {
      clearTimeout(closeTimer);
      closeTimer = null;
    }
    region = targetRegion;
    currentState = { status: "starting", userCode: "", verificationUrl: "", message: "正在请求官方 OAuth 设备码…", region, expiresIn: 0 };
    render();
    void Monitor.startDesktopLogin(targetRegion).catch((err) => {
      currentState = { status: "error", userCode: "", verificationUrl: "", message: String(err), region, expiresIn: 0 };
      render();
    });
  };

  const render = () => {
    const st = currentState;
    const activeRegion = st.region || region || "mainland-cn";
    overlay.querySelectorAll<HTMLButtonElement>("#olRegionSeg .seg-btn").forEach((btn) => {
      btn.classList.toggle("active", btn.dataset.region === activeRegion);
    });
    q("olStatus").textContent = st.message || st.status;
    q("olStatus").dataset.kind = st.status;

    const showCode = !!st.userCode && (st.status === "pending" || st.status === "starting");
    q("olCodeBox").style.display = showCode ? "" : "none";
    if (showCode) q("olCode").textContent = st.userCode;

    const openBtn = q<HTMLButtonElement>("olOpenBtn");
    const retryBtn = q<HTMLButtonElement>("olRetryBtn");
    const cancelBtn = q<HTMLButtonElement>("olCancelBtn");
    retryBtn.style.display = "none";
    cancelBtn.textContent = "取消";
    openBtn.style.display = "";

    switch (st.status) {
      case "starting":
        openBtn.disabled = true;
        break;
      case "pending":
        openBtn.disabled = !st.verificationUrl;
        openBtn.textContent = "打开官方授权页";
        break;
      case "authenticated":
        openBtn.style.display = "none";
        cancelBtn.textContent = "关闭";
        cancelBtn.classList.add("primary-btn");
        break;
      default:
        openBtn.style.display = "none";
        retryBtn.style.display = "";
        cancelBtn.textContent = "关闭";
        break;
    }
    if (st.status !== "authenticated") cancelBtn.classList.remove("primary-btn");
  };

  function onKeyDown(e: KeyboardEvent) {
    if (e.key === "Escape") {
      e.preventDefault();
      e.stopPropagation();
      closeFn(true);
    }
  }

  closeActiveDialog = closeFn;
  overlay.addEventListener("mousedown", (e) => {
    if (e.target === overlay) closeFn(true);
  });
  q("olClose").addEventListener("click", () => closeFn(true));
  q("olCancelBtn").addEventListener("click", () => closeFn(true));
  q("olRetryBtn").addEventListener("click", () => startLogin(region || currentState.region || "mainland-cn"));
  q("olOpenBtn").addEventListener("click", () => {
    const url = currentState.verificationUrl;
    if (url) void Monitor.openDesktopLoginURL(url).catch(() => {});
  });
  overlay.querySelectorAll<HTMLButtonElement>("#olRegionSeg .seg-btn").forEach((btn) => {
    btn.addEventListener("click", () => {
      const next = btn.dataset.region || "mainland-cn";
      if (next !== (currentState.region || region)) startLogin(next);
    });
  });
  document.addEventListener("keydown", onKeyDown, true);

  unsub = events.desktopLogin.on((st) => {
    if (closed) return;
    currentState = st;
    if (st.region) region = st.region;
    render();
    if (st.status === "authenticated" && !succeeded) {
      succeeded = true;
      void Promise.resolve(options.onSuccess?.()).catch(() => {});
      closeTimer = setTimeout(() => closeFn(false), 800);
    }
  });

  render();
  const initialRegionPromise = region
    ? Promise.resolve(region)
    : Monitor.getDesktopLoginState().then((st) => st.region || "mainland-cn").catch(() => "mainland-cn");
  void Promise.all([initialRegionPromise, cancelChain]).then(([initialRegion]) => {
    if (!closed) startLogin(initialRegion);
  });
}
