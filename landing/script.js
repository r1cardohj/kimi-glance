const header = document.getElementById("siteHeader");
const navToggle = document.getElementById("navToggle");
const siteNav = document.getElementById("siteNav");

function updateHeader() {
  header.classList.toggle("scrolled", window.scrollY > 16);
}
window.addEventListener("scroll", updateHeader, { passive: true });
updateHeader();

navToggle.addEventListener("click", () => {
  const open = siteNav.classList.toggle("open");
  navToggle.setAttribute("aria-expanded", String(open));
  navToggle.setAttribute("aria-label", open ? "关闭导航" : "打开导航");
});
siteNav.querySelectorAll("a").forEach((link) => {
  link.addEventListener("click", () => {
    siteNav.classList.remove("open");
    navToggle.setAttribute("aria-expanded", "false");
  });
});

const scenarios = {
  calm: { five: 12, month: 24, color: "#1787ff", note: "预计重置前仍有充足余量", heroFive: 3, heroMonth: 13, insight: "按当前速率很从容", tag: "安全", warn: false },
  fast: { five: 46, month: 37, color: "#278bff", note: "消耗速度上升，持续观察中", heroFive: 24, heroMonth: 18, insight: "速度略快 · 仍在安全线", tag: "关注", warn: false },
  warn: { five: 86, month: 72, color: "#f59e0b", note: "按当前速度可能提前耗尽", heroFive: 82, heroMonth: 64, insight: "预计重置前可能耗尽", tag: "留意", warn: true },
};

const scenarioButtons = document.querySelectorAll(".scenario-tabs button");
scenarioButtons.forEach((button) => {
  button.addEventListener("click", () => {
    const s = scenarios[button.dataset.scenario];
    scenarioButtons.forEach((b) => b.classList.toggle("active", b === button));
    document.getElementById("demoFiveValue").textContent = `${s.five}%`;
    document.getElementById("demoMonthValue").textContent = `${s.month}%`;
    document.getElementById("demoFiveBar").style.width = `${s.five}%`;
    document.getElementById("demoMonthBar").style.width = `${s.month}%`;
    document.getElementById("demoFiveBar").style.background = s.color;
    document.getElementById("demoMonthBar").style.background = s.color;
    const forecast = document.getElementById("demoForecast");
    forecast.textContent = s.note;
    forecast.classList.toggle("warn", s.warn);

    document.getElementById("heroFive").textContent = `${s.heroFive}%`;
    document.getElementById("heroMonth").textContent = `${s.heroMonth}%`;
    document.getElementById("heroFiveBar").style.width = `${s.heroFive}%`;
    document.getElementById("heroMonthBar").style.width = `${s.heroMonth}%`;
    document.getElementById("heroFiveBar").style.background = s.color;
    document.getElementById("heroMonthBar").style.background = s.color;
    document.getElementById("heroInsight").textContent = s.insight;
    const tag = document.getElementById("heroTrend");
    tag.textContent = s.tag;
    tag.classList.toggle("warn", s.warn);
  });
});

const stage = document.getElementById("desktopStage");
const avoidBtn = document.getElementById("avoidDemoBtn");
const avoidStatus = document.getElementById("avoidStatus");
const avoidDot = document.getElementById("avoidDot");
const stageToast = document.getElementById("stageToast");
let avoidTimerOne;
let avoidTimerTwo;

avoidBtn.addEventListener("click", () => {
  clearTimeout(avoidTimerOne);
  clearTimeout(avoidTimerTwo);
  avoidBtn.disabled = true;
  stage.classList.remove("is-safe");
  stage.classList.add("is-crowded");
  avoidDot.classList.add("busy");
  avoidStatus.textContent = "检测到桌面组件重叠 · 正在寻找最近空位…";
  stageToast.classList.remove("show");

  avoidTimerOne = setTimeout(() => {
    stage.classList.remove("is-crowded");
    stage.classList.add("is-safe");
    avoidStatus.textContent = "已自动避让 · 与原生组件保持 12px 间距";
    stageToast.classList.add("show");
  }, 700);

  avoidTimerTwo = setTimeout(() => {
    avoidDot.classList.remove("busy");
    avoidBtn.disabled = false;
    avoidBtn.innerHTML = '再演示一次 <svg><use href="#i-arrow"></use></svg>';
  }, 1450);
});

let toastTimer;
function showToast(message) {
  const toast = document.getElementById("toast");
  toast.textContent = message;
  toast.classList.add("show");
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toast.classList.remove("show"), 1800);
}

document.querySelectorAll(".copy-btn").forEach((button) => {
  button.addEventListener("click", () => {
    const codeElement = document.getElementById(button.dataset.copy);
    const code = codeElement.textContent;
    if (navigator.clipboard && navigator.clipboard.writeText) {
      navigator.clipboard.writeText(code).then(
        () => showToast("安装命令已复制到剪贴板"),
        () => showToast("复制被浏览器拦截，请手动复制命令")
      );
    } else {
      showToast("请选中命令并复制");
    }
  });
});

document.querySelectorAll("details").forEach((item) => {
  item.addEventListener("toggle", () => {
    if (!item.open) return;
    document.querySelectorAll("details").forEach((other) => {
      if (other !== item) other.open = false;
    });
  });
});
