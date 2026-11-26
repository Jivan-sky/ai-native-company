import { el } from "../core/dom";

// 右下角的对话面板：像浏览器里的侧边助手，点开在右侧滑出。
//
// 它背后接的是 **ANC 自己的 super agent**（`/api/chat`，走闸、预算、限流、台账）。
// 所以面板里能看见的不只是回答，还有：调了哪个工具、花了多少、为什么被拒。

const guardianName = "我的刀盾";
// 脚掌位置固定，躯干、前爪和眼睑使用同一套原画坐标。
const portrait = () => el("span", { class: "guardian-sprite", "aria-hidden": "true" },
  el("span", { class: "guardian-pose" },
    el("img", { class: "guardian-portrait", src: "/anc-guardian.png", width: "704", height: "419", alt: "", draggable: "false" }),
    el("span", { class: "guardian-body" },
      el("span", { class: "guardian-eye" })),
    el("span", { class: "guardian-shield" })));

let panelOpen = false;
let token = "";

async function ensureToken(): Promise<string> {
  if (token !== "") return token;
  const res = await fetch("/api/chat/session", { method: "POST" });
  if (!res.ok) {
    const body = await res.text();
    throw new Error(`拿不到会话票（HTTP ${res.status}）：${body.slice(0, 120)}`);
  }
  const j = (await res.json()) as { token: string };
  token = j.token;
  return token;
}

// 发一条，边收边写进气泡。SSE 帧按空行切；`data:` 里是 JSON。
async function send(text: string, log: HTMLElement, out: HTMLElement, meta: HTMLElement): Promise<void> {
  const tok = await ensureToken();
  const res = await fetch("/api/chat", {
    method: "POST",
    headers: { "Content-Type": "application/json", Authorization: "Bearer " + tok },
    body: JSON.stringify({ prompt: text }),
  });
  if (!res.ok || !res.body) {
    out.textContent = await humanError(res);
    return;
  }
  const reader = res.body.getReader();
  const dec = new TextDecoder();
  let buf = "";
  let acc = "";
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    buf += dec.decode(value, { stream: true });
    const frames = buf.split("\n\n");
    buf = frames.pop() ?? "";
    for (const f of frames) {
      const evLine = f.split("\n").find((l) => l.startsWith("event: "));
      const dataLine = f.split("\n").find((l) => l.startsWith("data: "));
      if (!dataLine) continue;
      let payload: any = {};
      try { payload = JSON.parse(dataLine.slice(6)); } catch { continue; }
      const ev = (evLine ?? "").slice(7).trim();
      if (ev === "delta" && payload.text) { acc += payload.text; out.textContent = acc; }
      if (ev === "tool") log.textContent = `→ 调用 ${payload.name}`;
      if (ev === "done") {
        const u = payload.usage ?? {};
        meta.textContent = `${payload.steps ?? "?"} 步 · in ${u.in ?? 0} / out ${u.out ?? 0}` +
          (payload.incomplete ? ` · 未完成：${payload.why ?? ""}` : "");
      }
    }
  }
}

export function mountChatPanel(): void {
  if (document.getElementById("anc-chat")) return;

  const list = el("div", { class: "chat-list" });
  const input = el("textarea", { class: "chat-input", rows: "2", "aria-label": "给我的刀盾提问", placeholder: "问问当前看板…" }) as HTMLTextAreaElement;
  const sendBtn = el("button", { class: "chat-send" }, "发送") as HTMLButtonElement;
  // 空状态给三个能直接点的问题：对着空框发呆是最差的开始。
  const ask = (q: string): HTMLElement => {
    const b = el("button", { class: "chat-eg", type: "button" }, q);
    b.addEventListener("click", () => { input.value = q; input.focus(); });
    return b;
  };
  const empty = el("div", { class: "chat-empty" },
    el("div", {}, "问问现在的情况："),
    el("div", {},
      ask("现在有什么要我做？"),
      ask("谁在等谁？"),
      ask("这个项目的卡点在哪？")));
  const status = el("span", { class: "chat-sub", role: "status" }, "ANC 看板助手");
  const petHint = el("span", { class: "guardian-pet-hint", "aria-live": "polite" }, "摸摸它");
  const petButton = el("button", { class: "guardian-pet-button", type: "button",
    "aria-label": "摸摸我的刀盾", title: "摸摸它" }, portrait(), petHint);
  let petTimer = 0;
  petButton.addEventListener("click", () => {
    window.clearTimeout(petTimer);
    if (petButton.classList.contains("is-petted")) {
      // 相同动作再次触发时回到起势；呼吸和聊天状态继续运行。
      for (const animation of petButton.getAnimations({ subtree: true })) {
        if (animation instanceof CSSAnimation && animation.animationName.startsWith("guardian-pet-")) {
          animation.currentTime = 0;
        }
      }
    } else {
      petButton.classList.add("is-petted");
    }
    petHint.textContent = "蹭蹭你的手";
    petTimer = window.setTimeout(() => {
      petButton.classList.remove("is-petted");
      petHint.textContent = "摸摸它";
    }, 1600);
  });
  const panel = el("div", { class: "chat-panel", id: "anc-chat-panel", role: "dialog", "aria-labelledby": "guardian-title" },
    el("div", { class: "chat-head" },
      el("div", { class: "guardian-identity" }, petButton,
        el("div", {}, el("strong", { id: "guardian-title" }, guardianName), status)),
      el("button", { class: "chat-close", type: "button", "aria-label": "收起我的刀盾", title: "收起" }, "×")),
    empty, list,
    el("div", { class: "chat-compose" }, input, sendBtn),
  );

  const launcher = el("button", {
    class: "chat-launcher guardian-launcher", id: "anc-chat", type: "button", title: "打开我的刀盾",
    "aria-label": "打开我的刀盾", "aria-controls": "anc-chat-panel", "aria-expanded": "false",
  }, el("span", { class: "guardian-figure" }, portrait()), el("span", { class: "guardian-tag" }, guardianName));
  document.body.append(launcher, panel);

  let greetingTimer = 0;
  const toggle = (open: boolean): void => {
    panelOpen = open;
    panel.classList.toggle("open", open);
    window.clearTimeout(greetingTimer);
    panel.classList.toggle("greeting", open);
    if (open) greetingTimer = window.setTimeout(() => panel.classList.remove("greeting"), 1100);
    launcher.setAttribute("aria-expanded", String(open));
    launcher.title = (open ? "收起" : "打开") + guardianName;
    launcher.setAttribute("aria-label", launcher.title);
    if (open) input.focus();
    else launcher.focus({ preventScroll: true });
  };
  // 悬浮球可以拖：它挡住右下角那块内容（在 1258×600 下压住「要我做」那行）。
  // 拖拽与点击要分开 —— 移动超过 4px 才算拖，否则还是"点一下打开面板"。
  //
  // 位置存 localStorage，刷新后还在原地；越界会被夹回可视区（换屏幕/缩窗口时）。
  const CHAT_POS = "anc.chat.pos";
  const clamp = (x: number, y: number): { x: number; y: number } => {
    const w = window.innerWidth, h = window.innerHeight;
    return {
      x: Math.max(8, Math.min(w - launcher.offsetWidth - 8, x)),
      y: Math.max(8, Math.min(h - launcher.offsetHeight - 8, y)),
    };
  };
  const place = (x: number, y: number): void => {
    const p = clamp(x, y);
    launcher.style.left = p.x + "px";
    launcher.style.top = p.y + "px";
    launcher.style.right = "auto";
    launcher.style.bottom = "auto";
  };
  try {
    const raw = localStorage.getItem(CHAT_POS);
    if (raw) {
      const p = JSON.parse(raw) as { x: number; y: number };
      if (Number.isFinite(p?.x) && Number.isFinite(p?.y)) place(p.x, p.y);
    }
  } catch { /* 隐私模式不记 */ }
  window.addEventListener("resize", () => {
    const r = launcher.getBoundingClientRect();
    if (launcher.style.left !== "") place(r.left, r.top);
  });

  let drag: { id: number; x: number; y: number; startX: number; startY: number; moved: boolean } | null = null;
  let suppressPointerClick = false;
  const motion = window.matchMedia("(prefers-reduced-motion: no-preference)");
  const releasePose = (): void => {
    launcher.style.removeProperty("--guardian-turn");
    launcher.style.removeProperty("--guardian-nod");
  };
  launcher.addEventListener("pointerleave", releasePose);
  launcher.addEventListener("pointerdown", (ev) => {
    if (!ev.isPrimary || ev.button !== 0) return;
    suppressPointerClick = false;
    const r = launcher.getBoundingClientRect();
    drag = { id: ev.pointerId, x: r.left, y: r.top, startX: ev.clientX, startY: ev.clientY, moved: false };
    launcher.setPointerCapture(ev.pointerId);
  });
  launcher.addEventListener("pointermove", (ev) => {
    if (!drag) {
      if (ev.isPrimary && ev.pointerType !== "touch" && motion.matches) {
        const rect = launcher.getBoundingClientRect();
        const x = (ev.clientX - rect.left) / rect.width - .5;
        const y = (ev.clientY - rect.top) / rect.height - .5;
        launcher.style.setProperty("--guardian-turn", (x * 20).toFixed(2) + "deg");
        launcher.style.setProperty("--guardian-nod", (y * -12).toFixed(2) + "deg");
      }
      return;
    }
    if (ev.pointerId !== drag.id) return;
    const dx = ev.clientX - drag.startX, dy = ev.clientY - drag.startY;
    if (!drag.moved && Math.abs(dx) + Math.abs(dy) < 4) return;
    if (!drag.moved) releasePose();
    drag.moved = true;
    launcher.classList.add("dragging");
    place(drag.x + dx, drag.y + dy);
  });
  launcher.addEventListener("pointerup", (ev) => {
    if (drag?.id !== ev.pointerId) return;
    if (drag.moved) {
      suppressPointerClick = true;
      const r = launcher.getBoundingClientRect();
      try { localStorage.setItem(CHAT_POS, JSON.stringify({ x: Math.round(r.left), y: Math.round(r.top) })); } catch { /* 不记 */ }
    }
    drag = null;
    launcher.classList.remove("dragging");
  });
  launcher.addEventListener("lostpointercapture", () => {
    if (drag?.moved) place(drag.x, drag.y);
    drag = null;
    launcher.classList.remove("dragging");
  });

  launcher.addEventListener("click", (ev) => {
    if (suppressPointerClick && ev.detail > 0) { suppressPointerClick = false; return; }
    toggle(!panelOpen);
  });
  panel.addEventListener("keydown", (ev) => {
    if (ev.key === "Escape" && !ev.isComposing) { ev.preventDefault(); toggle(false); }
  });
  (panel.querySelector(".chat-close") as HTMLElement).addEventListener("click", () => toggle(false));

  let activeRequests = 0;
  const submit = async (): Promise<void> => {
    const text = input.value.trim();
    if (text === "") return;
    input.value = "";
    empty.remove();
    list.append(el("div", { class: "chat-msg user" }, el("div", { class: "chat-role" }, "我"), el("div", { class: "chat-text" }, text)));
    const waiting = el("span", { class: "guardian-wait" }, "正在等待回复…");
    const out = el("div", { class: "chat-text" }, waiting);
    const log = el("div", { class: "chat-tool" }, "");
    const meta = el("div", { class: "chat-meta" }, "");
    const agent = el("div", { class: "chat-msg agent", "aria-busy": "true" },
      el("div", { class: "chat-role" }, guardianName), out, log, meta);
    list.append(agent);
    list.scrollTop = list.scrollHeight;
    activeRequests++;
    status.textContent = "正在处理提问…";
    panel.classList.add("streaming");
    launcher.classList.add("busy");
    try {
      await send(text, log, out, meta);
    } catch (e) {
      out.textContent = "出错：" + (e instanceof Error ? e.message : String(e));
    } finally {
      if (out.contains(waiting)) out.textContent = "本次没有返回回复正文。";
      agent.setAttribute("aria-busy", "false");
      activeRequests--;
      if (activeRequests === 0) {
        status.textContent = "ANC 看板助手";
        panel.classList.remove("streaming");
        launcher.classList.remove("busy");
      }
    }
    list.scrollTop = list.scrollHeight;
  };
  sendBtn.addEventListener("click", () => void submit());
  input.addEventListener("keydown", (ev) => {
    if (ev.key === "Enter" && !ev.shiftKey && !ev.isComposing && ev.keyCode !== 229) { ev.preventDefault(); void submit(); }
  });
}

// humanError 把服务端的机器话翻成一句人话。
//
// 原来这里直接把响应体截 300 字贴出来，于是用户打一句「你好」，屏幕上出现
// {"error":"拒绝","reason":"令牌读不懂"} —— 对方要的是对话，我们回给他一个 JSON。
// 这比自己不懂更糟：它让人确认"这东西坏了"。
async function humanError(res: Response): Promise<string> {
  let raw = "";
  try { raw = await res.text(); } catch { /* 读不到就只能报状态码 */ }
  let j: { error?: string; reason?: string } | null = null;
  try { j = JSON.parse(raw) as { error?: string; reason?: string }; } catch { j = null; }
  const why = (j && (j.reason || j.error)) || "";
  switch (res.status) {
    case 501:
      // 没配模型端点：这是**部署时少给了参数**，不是用户做错了什么。
      return "这个看板还没接模型，所以对话用不了。\n" +
        "启动看板时加上 --chat-base-url 和 --chat-model 就有了；不加也没关系 —— 看板其余部分不依赖它。";
    case 401:
    case 403:
      return "这次对话没有拿到授权（看板给界面发的那张短时票没被接受）。\n" +
        (why ? "服务端说：" + why : "") + "\n换个页面再回来会重新取票。";
    case 429:
      return "问得太快了，歇一下再试。";
    case 503:
      return "对话服务暂时不可用。\n" + (why ? "原因：" + why : "") +
        "\n（看板其余部分不受影响，可以继续用。）";
  }
  if (why) return "没成功：" + why;
  return "没成功（HTTP " + res.status + "）。服务端没有给原因 —— 这是它的问题，不是你的输入问题。";
}
