import { isMyGo } from "mygo-runtime";
import { Monitor, events } from "./mygo";
import type { QuestionAnswerInput, SessionOverview, Settings } from "./mygo";

type ActionSession = SessionOverview["items"][number];

function el<T extends HTMLElement = HTMLElement>(id: string): T {
  return document.getElementById(id) as T;
}

function escapeHtml(s: string): string {
  return s.replace(/[&<>"']/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" })[c]!);
}

const BADGE_CHECK_SVG = `<svg class="iw-badge-check" viewBox="0 0 16 16" width="12" height="12" xmlns="http://www.w3.org/2000/svg"><path d="M3.4 8.2 6.5 11.3 12.6 4.7" fill="none" stroke="currentColor" stroke-width="2.1" stroke-linecap="round" stroke-linejoin="round"/></svg>`;

function errText(e: unknown): string {
  if (e instanceof Error && e.message) return e.message;
  if (e && typeof e === "object" && "message" in e) return String((e as { message: unknown }).message);
  return String(e);
}

function emptyAnswer(kind: string): QuestionAnswerInput {
  return { kind, optionId: "", optionIds: [], text: "", otherText: "" };
}

function answerReady(a: QuestionAnswerInput | undefined): boolean {
  if (!a) return false;
  switch (a.kind) {
    case "single":
      return !!a.optionId;
    case "multi":
      return a.optionIds.length > 0;
    case "other":
      return a.text.trim().length > 0;
    case "multi_with_other":
      return a.optionIds.length > 0 || a.otherText.trim().length > 0;
    case "skipped":
      return true;
    default:
      return false;
  }
}

function effectiveAnswer(qid: string, multi: boolean, selected: string[], customText: string): QuestionAnswerInput | undefined {
  if (multi) {
    const t = customText.trim();
    if (t && selected.length > 0) return { ...emptyAnswer("multi_with_other"), optionIds: [...selected], otherText: t };
    if (selected.length > 0) return { ...emptyAnswer("multi"), optionIds: [...selected] };
    if (t) return { ...emptyAnswer("other"), text: t };
    return undefined;
  }
  if (otherOpen.has(qid)) return { ...emptyAnswer("other"), text: customText };
  if (selected.length > 0) return { ...emptyAnswer("single"), optionId: selected[0]! };
  return undefined;
}

let settings: Settings | null = null;
let ov: SessionOverview | null = null;
let currentSessionId = "";
let targetKey = "";
let lastFp = "";
let busy = false;
let selectedByQ: Record<string, string[]> = {};
let customByQ: Record<string, string> = {};
let otherOpen = new Set<string>();
let skippedQ = new Set<string>();
let doneBanner = "";
let closeTimer: ReturnType<typeof setTimeout> | null = null;
let bannerTimer: ReturnType<typeof setTimeout> | null = null;
let errorText = "";

function applyTheme(theme: string, glassUI = false) {
  document.documentElement.dataset.colorScheme = theme;
  document.body.classList.toggle("glass-ui", glassUI);
}

function getTargets(): ActionSession[] {
  if (!ov) return [];
  return ov.items.filter((x) => (x.status === "approval" || x.status === "question") && x.pending);
}

function currentTarget(targets: ActionSession[]): ActionSession | null {
  if (targets.length === 0) return null;
  const idx = targets.findIndex((x) => x.id === currentSessionId);
  if (idx >= 0) return targets[idx]!;
  return targets[0]!;
}

function resetPerTargetState() {
  selectedByQ = {};
  customByQ = {};
  otherOpen = new Set();
  skippedQ = new Set();
  errorText = "";
}

let closingAnim = false;

function clearCloseTimer() {
  if (closeTimer) {
    clearTimeout(closeTimer);
    closeTimer = null;
  }
}

function closeDialogAnimated() {
  if (closingAnim || !isMyGo()) return;
  closingAnim = true;
  clearCloseTimer();
  const card = document.querySelector(".iw-card");
  if (card) card.classList.add("iw-closing");
  setTimeout(() => {
    void Monitor.closeInteractDialog();
  }, 200);
}

function renderShell() {
  document.body.classList.add("interact-page");
  const app = document.querySelector<HTMLDivElement>("#app")!;
  app.innerHTML = `
    <div class="card iw-card">
      <header class="iw-header">
        <span class="iw-logo">
          <svg viewBox="0 0 32 32" width="22" height="22" xmlns="http://www.w3.org/2000/svg">
            <rect x="0.5" y="0.5" width="31" height="31" rx="8" fill="#1783FF" />
            <rect x="9" y="10.5" width="5" height="8" rx="0.8" fill="#FFFFFF" />
            <rect x="18" y="10.5" width="5" height="8" rx="0.8" fill="#FFFFFF" />
          </svg>
        </span>
        <div class="iw-title-box">
          <div class="iw-title-row"><span class="iw-title" id="iwTitle">待处理</span><span class="iw-tool-tag" id="iwToolTag"></span></div>
          <div class="iw-sub" id="iwSub"></div>
        </div>
        <button type="button" class="iw-close" id="iwCloseBtn" title="收起窗口（Esc，不会拒绝请求）">×</button>
      </header>
      <div class="iw-error" id="iwError" style="display:none"></div>
      <div class="iw-body" id="iwBody"></div>
      <footer class="iw-footer" id="iwFooter"></footer>
      <div class="iw-toast" id="iwToast" style="display:none"></div>
    </div>`;

  el("iwCloseBtn").addEventListener("click", () => {
    closeDialogAnimated();
  });

  el("iwBody").addEventListener("input", (e) => {
    const ta = e.target as HTMLTextAreaElement;
    if (!ta.classList.contains("iw-other-input")) return;
    const qid = ta.dataset.qid || "";
    customByQ[qid] = ta.value;
    skippedQ.delete(qid);
    syncQuestionFoot();
  });

  el("iwBody").addEventListener("click", (e) => {
    if (busy) return;
    const btn = (e.target as HTMLElement).closest("button") as HTMLButtonElement | null;
    if (!btn) return;

    if (btn.dataset.skipQ) {
      const qid = btn.dataset.skipQ;
      if (skippedQ.has(qid)) skippedQ.delete(qid);
      else skippedQ.add(qid);
      renderDynamic();
      return;
    }
    if (btn.dataset.otherQ !== undefined) {
      const qid = btn.dataset.otherQ || "";
      skippedQ.delete(qid);
      if (otherOpen.has(qid)) {
        otherOpen.delete(qid);
        delete customByQ[qid];
        renderDynamic();
      } else {
        otherOpen.add(qid);
        renderDynamic(true, qid);
      }
      return;
    }
    if (btn.dataset.optQ !== undefined) {
      const qid = btn.dataset.optQ || "";
      const oid = btn.dataset.optId || "";
      const multi = btn.dataset.multi === "1";
      if (!qid || !oid) return;
      skippedQ.delete(qid);
      const cur = selectedByQ[qid] ? [...selectedByQ[qid]!] : [];
      if (multi) {
        const pos = cur.indexOf(oid);
        if (pos >= 0) cur.splice(pos, 1);
        else cur.push(oid);
      } else {
        cur.length = 0;
        cur.push(oid);
        otherOpen.delete(qid);
      }
      selectedByQ[qid] = cur;
      renderDynamic();
    }
  });

  el("iwFooter").addEventListener("click", (e) => {
    if (busy) return;
    const btn = (e.target as HTMLElement).closest("button") as HTMLButtonElement | null;
    if (!btn) return;

    if (btn.dataset.pager) {
      const targets = getTargets();
      if (targets.length < 2) return;
      const idx = targets.findIndex((x) => x.id === currentSessionId);
      const next = (Math.max(0, idx) + Number(btn.dataset.pager) + targets.length) % targets.length;
      currentSessionId = targets[next]!.id;
      targetKey = "";
      renderDynamic();
      return;
    }
    if (btn.dataset.appr) {
      const kind = btn.dataset.appr;
      if (kind === "approve") void submitApproval("approved", "", "");
      else if (kind === "session") void submitApproval("approved", "session", "");
      else if (kind === "reject") void submitApproval("rejected", "", "");
      return;
    }
    if (btn.dataset.apprLabel !== undefined) {
      void submitApproval("approved", "", btn.dataset.apprLabel || "");
      return;
    }
    if (btn.id === "iwSubmitBtn") {
      submitCurrentQuestions();
      return;
    }
    if (btn.id === "iwSkipAllBtn") {
      const t = currentTarget(getTargets());
      if (!t?.pending) return;
      const payload: Record<string, QuestionAnswerInput> = {};
      for (const q of t.pending.questions) payload[q.id] = emptyAnswer("skipped");
      void submitQuestionAnswers(payload);
    }
  });

  document.addEventListener("keydown", (e) => {
    if (e.key === "Escape") {
      e.preventDefault();
      closeDialogAnimated();
      return;
    }
    if (e.isComposing || e.ctrlKey || e.metaKey || e.altKey || busy) return;
    const tag = (e.target as HTMLElement)?.tagName;
    if (tag === "INPUT" || tag === "TEXTAREA") return;

    const t = currentTarget(getTargets());
    if (!t?.pending) return;
    if (t.pending.kind === "approval") {
      if (e.key === "1") {
        e.preventDefault();
        void submitApproval("approved", "", "");
      } else if (e.key === "2") {
        e.preventDefault();
        void submitApproval("approved", "session", "");
      } else if (e.key === "3") {
        e.preventDefault();
        void submitApproval("rejected", "", "");
      }
      return;
    }

    if (e.key === "Enter") {
      if (tag === "BUTTON") return;
      e.preventDefault();
      submitCurrentQuestions();
      return;
    }
    if (t.pending.questions.length === 1) {
      const q = t.pending.questions[0]!;
      const num = Number(e.key);
      if (Number.isInteger(num) && num >= 1 && num <= q.options.length + 1) {
        e.preventDefault();
        if (num <= q.options.length) {
          const oid = q.options[num - 1]!.id;
          const btn = el("iwBody").querySelector<HTMLButtonElement>(`button[data-opt-id="${CSS.escape(oid)}"]`);
          btn?.click();
        } else {
          const btn = el("iwBody").querySelector<HTMLButtonElement>(`button[data-other-q="${CSS.escape(q.id)}"]`);
          btn?.click();
        }
      }
    }
  });
}

function syncQuestionFoot() {
  const t = currentTarget(getTargets());
  if (!t?.pending || t.pending.kind !== "question") return;
  const qs = t.pending.questions;
  let done = 0;
  for (const q of qs) {
    if (skippedQ.has(q.id)) {
      done++;
      continue;
    }
    const eff = effectiveAnswer(q.id, q.multiSelect, selectedByQ[q.id] || [], customByQ[q.id] || "");
    if (answerReady(eff)) done++;
  }
  const hint = el("iwHint");
  if (hint) {
    hint.textContent = done === qs.length ? `已就绪 ${done}/${qs.length} · Enter 提交` : `已选 ${done}/${qs.length} · 可跳过未答题`;
    hint.classList.toggle("ok", done === qs.length);
  }
}

function computeFingerprint(): string {
  const targets = getTargets();
  const it = currentTarget(targets);
  return `${it?.id ?? ""}|${targets.length}|${it?.title ?? ""}|${it?.pending ? JSON.stringify(it.pending) : ""}`;
}

function renderDynamic(focusOther = false, focusQid = "") {
  if (closingAnim) return;
  clearCloseTimer();
  lastFp = computeFingerprint();
  const targets = getTargets();
  const titleEl = el("iwTitle");
  const tagEl = el("iwToolTag");
  const subEl = el("iwSub");
  const bodyEl = el("iwBody");
  const footEl = el("iwFooter");
  const prevScroll = bodyEl.scrollTop;

  const errEl = el("iwError");
  if (errorText) {
    errEl.style.display = "block";
    errEl.textContent = errorText;
  } else {
    errEl.style.display = "none";
    errEl.textContent = "";
  }

  if (targets.length === 0) {
    const isErrMsg = doneBanner.includes("已被处理");
    if (doneBanner && !isErrMsg) {
      titleEl.textContent = "操作已完成";
      tagEl.textContent = "";
      subEl.textContent = "";
      bodyEl.innerHTML = `<div class="iw-celebrate" title="点击立即收起">
        <div class="iw-celeb-icon">
          <svg viewBox="0 0 64 64" width="64" height="64" xmlns="http://www.w3.org/2000/svg">
            <circle class="iw-celeb-bg" cx="32" cy="32" r="29" />
            <circle class="iw-celeb-ring" cx="32" cy="32" r="29" />
            <path class="iw-celeb-path" d="M20 33.5 28 41.5 44.5 24.5" fill="none" />
          </svg>
        </div>
        <div class="iw-celebrate-title">${escapeHtml(doneBanner)}</div>
        <div class="iw-celebrate-sub">已同步到会话，窗口即将收起</div>
      </div>`;
      footEl.innerHTML = `<span class="iw-kbd-hint">点击上方区域可立即关闭</span><span class="iw-foot-spacer"></span><button type="button" class="iw-btn secondary" id="iwCloseEmpty">立即关闭</button>`;
      bodyEl.querySelector(".iw-celebrate")?.addEventListener("click", () => closeDialogAnimated());
      el("iwCloseEmpty").addEventListener("click", () => closeDialogAnimated());
      closeTimer = setTimeout(closeDialogAnimated, 1250);
      return;
    }
    titleEl.textContent = "没有待处理的操作";
    tagEl.textContent = "";
    subEl.textContent = "";
    bodyEl.innerHTML = `<div class="iw-empty">${doneBanner ? `<div class="iw-done-text">${escapeHtml(doneBanner)}</div>` : "当前没有需要审批或回答的事项"}</div>`;
    footEl.innerHTML = `<span class="iw-foot-spacer"></span><button type="button" class="iw-btn secondary" id="iwCloseEmpty">关闭窗口</button>`;
    el("iwCloseEmpty").addEventListener("click", () => closeDialogAnimated());
    closeTimer = setTimeout(closeDialogAnimated, 1100);
    return;
  }

  const it = currentTarget(targets)!;
  if (it.id !== currentSessionId) currentSessionId = it.id;
  const p = it.pending!;
  const isApproval = p.kind === "approval";

  const newKey = `${it.id}/${p.id}`;
  const switchedTarget = newKey !== targetKey;
  if (switchedTarget) {
    targetKey = newKey;
    resetPerTargetState();
  }

  titleEl.textContent = isApproval ? "等待你的审批" : "等待你的回答";
  tagEl.textContent = isApproval ? (p.toolName || "工具调用") : "Kimi 提问";
  subEl.textContent = it.title + (it.project ? ` · ${it.project}` : "");

  if (isApproval) {
    const riskBanner = p.risk
      ? `<div class="iw-risk-banner ${p.risk === "high" ? "high" : "med"}"><b>${p.risk === "high" ? "高风险操作" : "请注意风险"}</b>${p.riskReason ? `<span>${escapeHtml(p.riskReason)}</span>` : ""}</div>`
      : "";
    bodyEl.innerHTML = `
      ${riskBanner}
      ${p.cwd ? `<div class="iw-cwd-line"><span>目录</span><code>${escapeHtml(p.cwd)}</code></div>` : ""}
      <div class="iw-sec-label">${p.action && p.action !== p.body ? escapeHtml(p.action) : "待执行内容"}</div>
      <pre class="iw-cmd">${escapeHtml(p.body || p.action || "无详情")}</pre>`;

    const disabledCls = !p.id ? "disabled" : "";
    const optionBtns = p.options.length > 0
      ? p.options.map((o, i) => `<button type="button" class="iw-btn ${i === 0 ? "primary" : "secondary"} ${disabledCls}" data-appr-label="${escapeHtml(o.label)}" title="${escapeHtml(o.description || o.label)}">${escapeHtml(o.label)}</button>`).join("")
      : "";
    footEl.innerHTML = `
      ${targets.length > 1 ? `<button type="button" class="iw-pager-btn" data-pager="-1" title="上一个">‹</button><span class="iw-pager-text">${targets.findIndex((x) => x.id === it.id) + 1}/${targets.length}</span><button type="button" class="iw-pager-btn" data-pager="1" title="下一个">›</button>` : `<span class="iw-kbd-hint">快捷键 1 批准 · 2 本会话 · 3 拒绝</span>`}
      <span class="iw-foot-spacer"></span>
      <button type="button" class="iw-btn danger-ghost ${disabledCls}" data-appr="reject" title="拒绝本次调用（快捷键 3）">拒绝</button>
      ${optionBtns || `<button type="button" class="iw-btn secondary ${disabledCls}" data-appr="session" title="本会话内同类操作不再询问（快捷键 2）">本会话允许</button><button type="button" class="iw-btn primary ${disabledCls}" data-appr="approve" title="批准本次调用（快捷键 1）">批准</button>`}`;
    bodyEl.scrollTop = switchedTarget ? 0 : prevScroll;
    if (switchedTarget) { bodyEl.classList.remove("iw-enter"); void bodyEl.offsetWidth; bodyEl.classList.add("iw-enter"); }
  } else {
    bodyEl.innerHTML = p.questions.map((q, qi) => {
      const selArr = selectedByQ[q.id] || [];
      const isSkipped = skippedQ.has(q.id);
      const customTxt = customByQ[q.id] || "";
      const isOtherOpen = otherOpen.has(q.id);
      const opts = q.options.map((o, oi) => {
        const sel = !isSkipped && (q.multiSelect ? selArr.includes(o.id) : selArr.includes(o.id) && !isOtherOpen);
        return `<button type="button" class="iw-opt${sel ? " sel" : ""}" data-opt-q="${escapeHtml(q.id)}" data-opt-id="${escapeHtml(o.id)}" data-multi="${q.multiSelect ? 1 : 0}" title="${escapeHtml(o.description ? o.label + " — " + o.description : o.label)}">
          <span class="iw-num${sel ? " on" : ""}">${sel ? BADGE_CHECK_SVG : oi + 1}</span>
          <span class="iw-opt-body">
            <span class="iw-opt-label">${escapeHtml(o.label)}</span>
            ${o.description ? `<span class="iw-opt-desc">${escapeHtml(o.description)}</span>` : ""}
          </span>
        </button>`;
      }).join("");
      const showOther = q.allowOther || isOtherOpen;
      const otherSel = !isSkipped && isOtherOpen;
      const otherNum = q.options.length + 1;
      return `<div class="iw-q${isSkipped ? " skipped" : ""}">
        <div class="iw-q-top">
          ${q.header ? `<span class="iw-q-tag">${escapeHtml(q.header)}</span>` : `<span class="iw-q-tag">问题 ${qi + 1}</span>`}
          <button type="button" class="iw-skip-btn${isSkipped ? " on" : ""}" data-skip-q="${escapeHtml(q.id)}">${isSkipped ? "已跳过 · 点击恢复" : "跳过本题"}</button>
        </div>
        <div class="iw-q-title">${escapeHtml(q.question)}</div>
        ${q.body ? `<div class="iw-q-body">${escapeHtml(q.body)}</div>` : ""}
        <div class="iw-opts">${opts}
        ${showOther ? `
          <div class="iw-other-wrap">
            <button type="button" class="iw-opt iw-opt-other${otherSel ? " sel" : ""}" data-other-q="${escapeHtml(q.id)}">
              <span class="iw-num${otherSel ? " on" : ""}">${otherSel ? BADGE_CHECK_SVG : otherNum}</span>
              <span class="iw-opt-body"><span class="iw-opt-label">${escapeHtml(q.otherLabel || "自定义回答")}</span><span class="iw-opt-desc">${otherSel ? "正在输入自定义内容" : "点击输入自己的想法"}</span></span>
            </button>
            ${isOtherOpen ? `<textarea class="iw-other-input" rows="2" data-qid="${escapeHtml(q.id)}" placeholder="输入自定义内容，直接打字即可…">${escapeHtml(customTxt)}</textarea>` : ""}
          </div>` : ""}
        </div>
      </div>`;
    }).join("");
    bodyEl.scrollTop = switchedTarget ? 0 : prevScroll;
    if (switchedTarget) {
      bodyEl.classList.remove("iw-enter");
      void bodyEl.offsetWidth;
      bodyEl.classList.add("iw-enter");
    }

    footEl.innerHTML = `
      ${targets.length > 1 ? `<button type="button" class="iw-pager-btn" data-pager="-1">‹</button><span class="iw-pager-text">${targets.findIndex((x) => x.id === it.id) + 1}/${targets.length}</span><button type="button" class="iw-pager-btn" data-pager="1">›</button>` : ""}
      <span class="iw-kbd-hint" id="iwHint" style="${targets.length > 1 ? "margin-left:4px" : ""}"></span>
      <span class="iw-foot-spacer"></span>
      <button type="button" class="iw-btn ghost" id="iwSkipAllBtn">全部跳过</button>
      <button type="button" class="iw-btn primary" id="iwSubmitBtn">提交回答</button>`;
    syncQuestionFoot();

    if (focusOther && focusQid) {
      const areas = bodyEl.querySelectorAll<HTMLTextAreaElement>(".iw-other-input");
      for (const a of areas) {
        if (a.dataset.qid === focusQid) {
          a.focus();
          a.scrollIntoView({ block: "nearest" });
          break;
        }
      }
    }
  }
}

function showToastBanner(text: string) {
  doneBanner = text;
  const t = el("iwToast");
  t.textContent = "✓ " + text;
  t.style.display = "block";
  if (bannerTimer) clearTimeout(bannerTimer);
  bannerTimer = setTimeout(() => {
    t.style.display = "none";
    doneBanner = "";
  }, 1100);
}

function submitCurrentQuestions() {
  const t = currentTarget(getTargets());
  if (!t?.pending || t.pending.kind !== "question") return;
  const qs = t.pending.questions;
  const payload: Record<string, QuestionAnswerInput> = {};
  for (const q of qs) {
    if (skippedQ.has(q.id)) {
      payload[q.id] = emptyAnswer("skipped");
      continue;
    }
    const eff = effectiveAnswer(q.id, q.multiSelect, selectedByQ[q.id] || [], customByQ[q.id] || "");
    if (!answerReady(eff)) {
      errorText = "还有题目未作答：请选择选项、填写自定义内容，或点右上角「跳过本题」。";
      renderDynamic();
      return;
    }
    payload[q.id] = eff!;
  }
  void submitQuestionAnswers(payload);
}

async function afterSuccessRefresh(okText: string) {
  sessionsSet(await Monitor.getSessions());
  busy = false;
  const rem = getTargets();
  errorText = "";
  if (rem.length === 0) {
    doneBanner = okText;
    renderDynamic();
    closeTimer = setTimeout(closeDialogAnimated, 1250);
  } else {
    renderDynamic();
    showToastBanner(okText);
  }
}

function sessionsSet(next: SessionOverview) {
  ov = next;
}

async function submitApproval(decision: string, scope: string, label: string) {
  if (busy || !isMyGo()) return;
  const t = currentTarget(getTargets());
  if (!t?.pending || !t.pending.id) return;
  busy = true;
  errorText = "";
  el("iwBody").classList.add("busy-dim");
  try {
    await Monitor.respondApproval(t.id, t.pending.id, decision, scope, label);
    const okText = decision === "approved" ? (scope === "session" ? "已批准（本会话允许）" : "已批准") : "已拒绝";
    el("iwBody").classList.remove("busy-dim");
    await afterSuccessRefresh(okText);
  } catch (err) {
    el("iwBody").classList.remove("busy-dim");
    busy = false;
    await handleSubmitError(err);
  }
}

async function submitQuestionAnswers(payload: Record<string, QuestionAnswerInput>) {
  if (busy || !isMyGo()) return;
  const t = currentTarget(getTargets());
  if (!t?.pending || !t.pending.id) return;
  busy = true;
  errorText = "";
  el("iwBody").classList.add("busy-dim");
  try {
    await Monitor.respondQuestion(t.id, t.pending.id, payload);
    el("iwBody").classList.remove("busy-dim");
    await afterSuccessRefresh("已提交回答");
  } catch (err) {
    el("iwBody").classList.remove("busy-dim");
    busy = false;
    await handleSubmitError(err);
  }
}

async function handleSubmitError(err: unknown) {
  const msg = errText(err);
  try {
    sessionsSet(await Monitor.getSessions());
  } catch { /* keep */ }
  const rem = getTargets();
  if (msg.includes("已被处理、取消或超时") || rem.length === 0) {
    doneBanner = "该请求已被处理或已超时";
    renderDynamic();
    closeTimer = setTimeout(closeDialogAnimated, 1200);
  } else {
    errorText = msg;
    renderDynamic();
  }
}

export async function mountInteractWindow() {
  document.title = "Kimi Glance 待处理确认";
  if (isMyGo()) {
    settings = await Monitor.getSettings();
    applyTheme(settings.theme, settings.glassUI);
    events.settings.on((s) => {
      settings = s;
      applyTheme(s.theme, s.glassUI);
    });
    ov = await Monitor.getSessions();
    const hint = await Monitor.consumeInteractSessionHint();
    const targets = getTargets();
    if (hint && targets.some((x) => x.id === hint)) currentSessionId = hint;
    else if (targets[0]) currentSessionId = targets[0].id;

    renderShell();
    renderDynamic();

    events.sessions.on((next) => {
      ov = next;
      if (!busy && computeFingerprint() !== lastFp) renderDynamic();
    });
    events.interactFocus.on((sid) => {
      const targets = getTargets();
      if (targets.some((x) => x.id === sid)) {
        currentSessionId = sid;
        targetKey = "";
        renderDynamic();
      }
    });
  } else {
    applyTheme("dark");
    ov = null;
    renderShell();
    renderDynamic();
  }
}
