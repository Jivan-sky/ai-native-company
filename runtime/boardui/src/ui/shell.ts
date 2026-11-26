import type { Data, Kid, Page } from "../core/types";
import { banner, dash, el, root } from "../core/dom";

import { icon, iconBox } from "../core/icons";
import { currentId } from "../core/query";
import { ROLES, type Role, allowed, currentDomain, currentRole, deniedReason, roleLabel, setDomain, setRole } from "../core/roles";
import { reload } from "../core/refresh";
import { cache } from "../core/state";

import { PAGES, pageFor } from "../router";

import { closeDrawer, mountDrawer } from "./drawer";
import { deniedState } from "./states";
import { track } from "../core/usage";
import { mountField, stopField } from "./field";
import { mountOrgGraph, stopOrgGraph } from "./orggraph";
import { closePalette, mountPalette, openPalette } from "./palette";
import { showToast } from "./toast";

// ---------- 主题 ----------
// 亮/暗只是同一套语义色的两组取值。选择存在 localStorage；没选过默认浅色。
// 切换后重新挂载一次外壳：Canvas 的颜色不是 CSS 能改的，必须按新主题重画。
export type Theme = "light" | "dark";
export function currentTheme(): Theme {
  return document.documentElement.dataset.theme === "light" ? "light" : "dark";
}
export function applyTheme(t: Theme): void {
  document.documentElement.dataset.theme = t;
  try { localStorage.setItem("anc.theme", t); } catch { /* 隐私模式不记 */ }
  shell();
}
const navGroups: Record<string, string> = {
  run: "运营", data: "运营", records: "运营", assets: "运营", system: "管理", team: "管理",
};

export let lastShellPage = "";

export function navBadge(p: Page, d: Data | null): Kid {
  if (!d) return "";
  if (p.id === "approvals" && d.approvals?.wired && d.approvals.count > 0) {
    return el("span", { class: "nav-badge hot" }, String(d.approvals.count));
  }
  if (p.id === "system" && d.runtime?.wired) {
    const n = d.runtime.bots.filter((b) => b.state === "fail").length;
    if (n > 0) return el("span", { class: "nav-badge hot" }, String(n));
  }
  // 「记录」页里既有卡点也有审计：两个角标并成一个，取更重的那个数。
  if (p.id === "records") {
    const cases = d.timeline?.wired ? d.timeline.cases.filter((c) => c.band === "red").length : 0;
    const audit = d.audit ? d.audit.bands.denied + d.audit.bands.failed : 0;
    const n = Math.max(cases, audit);
    if (n > 0) return el("span", { class: "nav-badge hot" }, String(n));
  }
  if (p.id === "system" && d.hot?.wired && d.hot.stale > 0) {
    return el("span", { class: "nav-badge gold" }, String(d.hot.stale));
  }
  return "";
}

export function sidebar(page: Page, d: Data | null): HTMLElement {
  const nav = el("nav", { class: "side-nav", "aria-label": "主导航" });
  let group = "";
  let box: HTMLElement | null = null;
  const role = currentRole();
  for (const p of PAGES) {
    if (!allowed(role, p.id)) continue;
    const section = navGroups[p.id] ?? "工作区";
    if (section !== group) {
      group = section;
      box = el("div", { class: "nav-group" }, el("div", { class: "nav-label" }, group));
      nav.append(box);
    }
    const a = el("a", {
      class: p.id === page.id ? "nav-item active" : "nav-item", href: "#/" + p.id,
      "aria-label": p.label, title: p.label + " · " + p.question,
    }, iconBox(p.icon), el("span", { class: "lab" }, p.label), navBadge(p, d));
    if (p.id === page.id) a.setAttribute("aria-current", "page");
    box?.append(a);
  }
  const c = d?.board?.company;
  const collapse = el("button", { class: "collapse-btn", type: "button", "aria-label": "收起或展开侧栏", title: "收起 / 展开侧栏" }, icon("chevronL", 14));
  collapse.addEventListener("click", () => {
    const app = document.querySelector<HTMLElement>(".app");
    app?.classList.toggle("rail-min");
    const min = app?.classList.contains("rail-min") ?? false;
    collapse.setAttribute("aria-expanded", String(!min));
    try { localStorage.setItem("anc.rail.min", min ? "1" : "0"); } catch { /* 隐私模式不记 */ }
  });
  // 拖拽改宽度：把手放在侧栏右缘，宽度存 localStorage。
  // 原来只能靠一个按钮在两档之间跳 —— 而每个团队想要的宽度不一样。
  const grip = el("div", { class: "side-resizer", "aria-hidden": "true" });
  grip.addEventListener("mousedown", (ev) => {
    ev.preventDefault();
    grip.classList.add("dragging");
    document.querySelector(".app")?.classList.add("dragging-rail");
    const side = grip.parentElement;
    if (!side) return;
    const startX = ev.clientX;
    const startW = side.getBoundingClientRect().width;
    const app = document.querySelector<HTMLElement>(".app");
    // 拖宽 = 明确表示"我要展开"。清掉收起态，否则宽度会被 56px 压回去（两个状态源打架）。
    app?.classList.remove("rail-min");
    try { localStorage.setItem("anc.rail.min", "0"); } catch { /* 不记 */ }
    // 记住"我要的宽度"，而不是 mouseup 那一刻量到的宽度 ——
    // 列宽有 0.25s 过渡，mouseup 时量到的还是动画中的中间值，
    // 存下来的就是这个错误数字（不变量检查抓到：356 → 327）。
    let wanted = Math.round(startW);
    const move = (e: MouseEvent): void => {
      const w = Math.max(200, Math.min(380, startW + (e.clientX - startX)));
      // 改的是版面唯一的那个变量，不是 aside 自己的宽度 —— 后者只会让它盖住正文。
      wanted = Math.round(w);
      app?.style.setProperty("--side-w", w + "px");
    };
    const up = (): void => {
      grip.classList.remove("dragging");
      document.removeEventListener("mousemove", move);
      document.removeEventListener("mouseup", up);
      try { localStorage.setItem("anc.rail.width", String(wanted)); } catch { /* 隐私模式不记 */ }
      app?.classList.remove("dragging-rail");
    };
    document.addEventListener("mousemove", move);
    document.addEventListener("mouseup", up);
  });
  const aside = el("aside", { class: "side", id: "board-sidebar" },
    el("div", { class: "side-brand" },
      el("a", { class: "studio-brand", href: "#/overview", "aria-label": "ANC 总览" },
        el("img", { class: "studio-mark", src: "/favicon.svg", alt: "", width: "32", height: "32" }),
        el("span", { class: "bt" }, el("b", {}, "ANC"), el("small", {}, "AI Native Company"))),
      collapse),
    searchButton("rail-search"), nav,
    el("div", { class: "side-workspace", title: c ? [c.platform, c.timezone].filter(Boolean).join(" · ") : "" },
      iconBox("building"), el("span", { class: "ws-text" },
        el("small", {}, "当前工作区"), el("b", {}, c ? dash(c.name) : "正在读取"))),
    grip);
  // 宽度必须在这里读回来。拖拽只改了 DOM 上的 style.width，而任何一次重绘
  // （点按钮 → API → shell()）都会重建这个 aside —— 不读回来，用户拖完点一下就弹回原位。
  // 这是"存了却没恢复"，等于没存。
  // 宽度恢复不在这里做 —— 此刻 .app 还是旧节点（新树还没挂上去）。
  // 统一在 shell() 挂载完成后调用 applyRailWidth()。
  return aside;
}

export function copyLink(): void {
  const url = location.href;
  if (navigator.clipboard && navigator.clipboard.writeText) {
    void navigator.clipboard.writeText(url).then(
      () => showToast("链接已复制"),
      () => showToast("复制失败，手动复制地址栏"),
    );
    return;
  }
  showToast("当前浏览器不支持剪贴板");
}

// 身份切换器（框架版）。
//
// 顶栏里一个 select 就够了 —— 不值得为四种角色做一个弹层。
// 但要说清它是演示：title 上写明「切换只影响这台浏览器，后端还没有鉴权」，
// 免得有人以为点一下就有了隔离。
export function roleSwitcher(page: Page): HTMLElement {
  const role = currentRole();
  const sel = el("select", {
    class: "role-switch",
    "aria-label": "当前身份（演示用，后端未接鉴权）",
    title: "演示身份：切换只影响这台浏览器；后端还没有鉴权",
  }) as HTMLSelectElement;
  for (const r of ROLES) {
    const opt = el("option", { value: r.id, title: r.note }, r.label) as HTMLOptionElement;
    if (r.id === role) opt.selected = true;
    sel.append(opt);
  }
  sel.addEventListener("change", () => {
    const next = sel.value as Role;
    setRole(next);
    // 换了身份，当前这一页可能就进不去了：先回总览，别把人留在一个空白页上。
    if (!allowed(next, page.id)) location.hash = "#/overview";
    shell();
  });
  return sel;
}

// 负责人的「自己那一摊」：演示身份没有真组织关系，所以域由他自己选。
// 只在负责人这一档出现 —— 别的角色选域没有意义。
export function domainSwitcher(page: Page, d: Data | null): Kid {
  if (currentRole() !== "lead") return "";
  const doms = d?.board?.domains ?? [];
  if (doms.length === 0) return "";
  const sel = el("select", {
    class: "role-switch",
    "aria-label": "当前负责的业务域（演示用）",
    title: "演示身份：选你负责的域；作业按写入目录反推归属",
  }) as HTMLSelectElement;
  for (const dm of doms) {
    const o = el("option", { value: dm.slug }, dm.name || dm.slug) as HTMLOptionElement;
    if (dm.slug === currentDomain()) o.selected = true;
    sel.append(o);
  }
  sel.addEventListener("change", () => { setDomain(sel.value); shell(); });
  return sel;
}

function searchButton(placement: string): HTMLElement {
  const cmd = el("button", { class: "cmd-btn " + placement, type: "button", "aria-label": "搜索与跳转", title: "搜索页面、成员、项目或 Agent" },
    icon("search", 16), el("span", { class: "label" }, "搜索与跳转"), el("kbd", { class: "kbd" }, isMac() ? "⌘ K" : "Ctrl K"));
  cmd.addEventListener("click", openPalette);
  return cmd;
}

export function topbar(page: Page, d: Data | null): HTMLElement {
  const menu = el("button", { class: "icon-btn menu-btn", type: "button", "aria-label": "打开导航", "aria-controls": "board-sidebar", "aria-expanded": "false" }, icon("menu", 17));
  menu.addEventListener("click", () => {
    const app = menu.closest(".app");
    const open = app?.classList.toggle("nav-open") ?? false;
    menu.setAttribute("aria-expanded", String(open));
    if (open) app?.querySelector<HTMLAnchorElement>(".nav-item.active")?.focus();
  });
  const refresh = el("button", { class: "icon-btn", type: "button", "aria-label": "刷新", title: "刷新" }, icon("refresh", 15));
  refresh.addEventListener("click", () => reload(true));
  const dark = currentTheme() === "dark";
  const themeBtn = el("button", { class: "icon-btn", type: "button", "aria-label": dark ? "切换到浅色" : "切换到深色", title: dark ? "切换到浅色" : "切换到深色" }, icon(dark ? "sun" : "moon", 15));
  themeBtn.addEventListener("click", () => applyTheme(dark ? "light" : "dark"));
  const copy = el("button", { class: "icon-btn", type: "button", "aria-label": "复制本页链接", title: "复制本页链接" }, icon("copy", 15));
  copy.addEventListener("click", copyLink);
  const roleSel = roleSwitcher(page);
  return el("header", { class: "topbar" },
    menu,
    el("div", { class: "page-location", "aria-label": "当前位置" },
      icon("grid", 14), el("span", {}, navGroups[page.id] ?? "工作区"),
      el("i", { "aria-hidden": "true" }, "/"), el("b", {}, page.label)),
    el("div", { class: "top-actions" },
      searchButton("mobile-search"),
      domainSwitcher(page, d),
      el("label", { class: "studio-role" }, el("span", {}, "演示身份"), roleSel),
      themeBtn, refresh, copy));
}

export function pageHead(page: Page): HTMLElement {
  return el("header", { class: "page-head studio-heading" }, el("h1", {}, page.label));
}

// 目录使用本次实际渲染的标题，切换标签或身份后会跟着内容重建。
// 页内跳转只滚动并移交焦点，保留 hash 路由及用户已选的筛选条件。
function pageOutline(col: HTMLElement): HTMLElement | null {
  const headings = Array.from(col.querySelectorAll<HTMLElement>(":scope > .sec > h2"));
  if (headings.length < 3) return null;
  const nav = el("nav", { class: "outline-links", "aria-label": "本页目录" });
  const outline = el("details", { class: "page-outline" },
    el("summary", {}, icon("strata", 15), "本页目录", icon("chevron", 14)), nav);
  if (window.matchMedia("(min-width: 1240px)").matches) outline.setAttribute("open", "");
  for (const heading of headings) {
    const title = heading.firstChild?.textContent?.trim();
    if (!title) continue;
    heading.tabIndex = -1;
    const jump = el("button", { type: "button" }, title);
    jump.addEventListener("click", () => {
      if (!window.matchMedia("(min-width: 1240px)").matches) outline.removeAttribute("open");
      heading.focus({ preventScroll: true });
      heading.scrollIntoView({ block: "start" });
    });
    nav.append(jump);
  }
  return outline;
}

// 进不去的一页，要说清是「你没这个权限」，不是「这里没东西」。
export function deniedPage(page: Page, role: Role): HTMLElement {
  return deniedState(
    deniedReason(role, page.label),
    "当前身份：" + roleLabel(role) + "。右上角可以切换角色（演示用，未接鉴权）。");
}

export function loadingBlock(): HTMLElement {
  return el("div", { class: "glass pad" },
    el("div", { class: "loading", style: "font-size:12.5px;margin-bottom:14px" }, "正在读取真相源…"),
    el("div", { class: "sk", style: "width:58%" }),
    el("div", { class: "sk", style: "width:82%" }),
    el("div", { class: "sk", style: "width:44%" }));
}

// 一页的渲染出错，只该让这一页报错，不该把整个外壳留在「读取中」。
// 报出来的是页面 id 和原始错误 —— 不猜原因，也不把异常吞掉。
export function pageCrash(page: Page, err: unknown): HTMLElement {
  const msg = err instanceof Error ? err.message : String(err);
  return banner("bad", "这一页渲染失败", [
    el("span", { class: "mono" }, page.id),
    el("br"),
    el("span", {}, msg),
    el("br"),
    el("span", { class: "quiet" }, "其余页面不受影响；刷新可重取一次数据。"),
  ]);
}

export function shell(): void {
  if (!root) return;
  const page = pageFor(currentId());
  const d = cache;
  const changedPage = d !== null && lastShellPage !== "" && page.id !== lastShellPage;
  // 换页才播进场；数据更新不播（见 app.ts quietRefresh 的 suppressEnter）。
  // 每次轮询都重播一遍进场，等于每 30 秒告诉用户"换了新页面"——那是噪音。
  const entering = d !== null && page.id !== lastShellPage && !enterAnimSuppressed();
  stopField();
  stopOrgGraph();
  closeDrawer();
  closePalette();

  const col = el("div", { class: "col" });
  const role = currentRole();
  col.append(pageHead(page));
  if (!d) {
    col.append(loadingBlock());
  } else if (!allowed(role, page.id)) {
    track("deny", page.id);
    col.append(deniedPage(page, role));

    lastShellPage = page.id;
  } else {
    track("page", page.id);
    try {
      for (const kid of page.view(d)) col.append(kid);
    } catch (err) {
      col.append(pageCrash(page, err));
    }

    lastShellPage = page.id;
  }
  if (entering) {
    Array.from(col.querySelectorAll("section")).forEach((sec, i) => {
      if (sec.classList.contains("page-head")) return;
      sec.classList.add("reveal");
      (sec as HTMLElement).style.animationDelay = String(Math.min(i, 6) * 0.055) + "s";
    });
    // 卡片再晚半拍落位：一层是页面分区，一层是分区里的实体。
    Array.from(col.querySelectorAll(".entity-card")).forEach((n, i) => {
      n.classList.add("rise");
      (n as HTMLElement).style.animationDelay = String(0.06 + Math.min(i, 10) * 0.045) + "s";
    });
  }
  document.title = page.label + " · " + (d?.board ? dash(d.board.company.name) : "ANC 看板");

  // 跳到内容：侧栏有十几个导航项，键盘用户每次换页都要按 18 下 Tab 才到正文。
  // 这是最便宜的修法（一行链接），也是唯一在不动导航结构的前提下能修的办法。
  const skip = el("a", { class: "skip-link", href: "#main" }, "跳到内容");
  skip.addEventListener("click", (ev) => {
    ev.preventDefault();
    const main = document.getElementById("main");
    main?.focus();
    main?.scrollIntoView({ block: "start" });
  });
  const outline = page.id !== "overview" && page.id !== "system" ? pageOutline(col) : null;
  const surface = el("div", { class: "page page-" + page.id }, col);
  if (outline) { surface.classList.add("has-outline"); surface.append(outline); }
  const app = el("div", { class: "app studio-shell" },
    skip, sidebar(page, d), el("div", { class: "side-scrim" }),
    el("div", { class: "main" }, topbar(page, d),
      el("main", { class: "pagewrap", id: "main", tabindex: "-1" },
        surface)));
  try {
    if (localStorage.getItem("anc.rail.min") === "1") app.classList.add("rail-min");
  } catch { /* 私密浏览使用默认展开侧栏。 */ }
  app.querySelector(".collapse-btn")?.setAttribute("aria-expanded", String(!app.classList.contains("rail-min")));
  app.append(mountDrawer(), mountPalette());
  root.replaceChildren(app);
  applyRailWidth();
  if (changedPage) window.scrollTo(0, 0);
  const closeNavigation = (): void => {
    if (!app.classList.contains("nav-open")) return;
    app.classList.remove("nav-open");
    const menu = app.querySelector<HTMLButtonElement>(".menu-btn");
    menu?.setAttribute("aria-expanded", "false");
    menu?.focus();
  };
  app.querySelector(".side-scrim")?.addEventListener("click", closeNavigation);
  app.querySelector(".side-nav")?.addEventListener("click", (ev) => {
    if (ev.target instanceof Element && ev.target.closest("a")) closeNavigation();
  });
  app.addEventListener("keydown", (ev) => { if (ev.key === "Escape") closeNavigation(); });

  if (page.id === "overview" && d !== null) {
    requestAnimationFrame(() => mountField(col, d));
  }
  if (page.id === "graph" && d !== null) {
    requestAnimationFrame(() => mountOrgGraph(col, d));
  }
}

// enterAnimSuppressed 由 app.ts 的静默刷新置位：数据变了要重绘，但不该播"换页"动画。
let suppressEnterAnim = false;
export function setSuppressEnter(v: boolean): void { suppressEnterAnim = v; }
function enterAnimSuppressed(): boolean { return suppressEnterAnim; }

// applyRailWidth：把记住的侧栏宽度写到**当前**的 .app 上。
//
// 必须在 shell() 挂载完成之后调 —— 在构建过程中调，写的是上一棵树。
// （这条 bug 是被 dev/ui-invariants.mjs 抓住的：跨页后宽度 316 → 246。）
export function applyRailWidth(): void {
  const app = document.querySelector<HTMLElement>(".app");
  if (!app) return;
  try {
    const saved = Number(localStorage.getItem("anc.rail.width"));
    if (Number.isFinite(saved) && saved > 0) app.style.setProperty("--side-w", Math.max(200, Math.min(380, saved)) + "px");
  } catch { /* 隐私模式不记 */ }
}

// 快捷键在 Mac 上该显示 ⌘K 而不是 Ctrl K —— 一个按不到的提示等于没有提示。
function isMac(): boolean {
  if (typeof navigator === "undefined") return false;
  return /Mac|iPhone|iPad/.test(navigator.platform || navigator.userAgent || "");
}
