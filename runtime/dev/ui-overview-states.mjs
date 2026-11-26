// Run in Ego Lite on a local board. Set globalThis.ANC_TEST_BOARD in the calling
// script if the board uses another port. Fixtures exist only in this test tab.
const base = globalThis.ANC_TEST_BOARD || "http://127.0.0.1:8787";
const task = await taskSpace("ANC 总览状态回归");
const page = task.page("p1");
const failures = [];
const check = (condition, description) => { if (!condition) failures.push(description); };

const approvals = { schema: "anc.approvals/v1", wired: true, count: 0, pending: [], signals: [] };
const runtime = {
  schema: "anc.runtime/v1", wired: true, gateway: "down", gateway_why: "socket 不存在",
  bots: ["a", "b", "c"].map((project) => ({ project, state: "fail", why: "gateway 没在跑" })),
  handlers: ["回归联系人"], extras: [],
};
const board = { schema: "anc.board/v3", company: { name: "回归组织" }, generated_at: "2026-01-21T07:12:00Z",
  domains: [], projects: [], members: [], roles: [], routing: [], agents: [] };
const issues = { ok: true, fatal: [], warn: [], error: "" };

async function show(role, rt, queue, hash = "/overview") {
  const responses = { "/api/runtime": rt, "/api/approvals": queue, "/api/board": board, "/api/issues": issues };
  const source = `if (location.origin === ${JSON.stringify(new URL(base).origin)}) {
    const getItem = Storage.prototype.getItem;
    const setItem = Storage.prototype.setItem;
    Storage.prototype.setItem = function(key, value) {
      if (this === localStorage && (key === "anc.role" || key === "anc.usage")) return;
      return setItem.call(this, key, value);
    };
    Storage.prototype.getItem = function(key) {
      if (this === localStorage && key === "anc.role") return ${JSON.stringify(role)};
      return getItem.call(this, key);
    };
    const fixtures = ${JSON.stringify(responses)};
    const original = window.fetch.bind(window);
    window.fetch = function(input, init) {
      const path = new URL(input.url || String(input), location.href).pathname;
      return Object.hasOwn(fixtures, path) ? Promise.resolve(Response.json(fixtures[path])) : original(input, init);
    };
  }`;
  const registration = await page.cdp("Page.addScriptToEvaluateOnNewDocument", { source });
  try {
    await page.goto(base + "/?regression=" + Date.now() + "#" + hash);
    await page.waitForFunction(() => document.querySelector("main h2") && !document.querySelector(".boot"), undefined, {timeout:10000});
    return await page.evaluate(() => ({
      text: document.querySelector("main").innerText,
      links: Array.from(document.querySelectorAll("main a"), (a) => a.getAttribute("href")),
      leader: document.querySelector(".ov-hero h2")?.textContent,
      groups: [...document.querySelectorAll(".rd-group")].map((g) => g.querySelectorAll(".rd-projects li").length),
      impact: document.querySelector(".rd-impact strong")?.textContent,
      approvalMetric: document.querySelector("main [aria-label='查看「待批」的口径']")?.textContent,
    }));
  } finally {
    await page.cdp("Page.removeScriptToEvaluateOnNewDocument", { identifier: registration.identifier });
  }
}

await page.goto(base);
const savedRole = await page.evaluate(() => localStorage.getItem("anc.role"));
try {
  const down = await show("super", runtime, approvals);
  check(down.leader?.includes("网关"), "共享网关故障应只给出一个主结论");
  check(down.links.includes("#/system?tab=runtime") && down.text.includes("回归联系人"), "告警应直达依据并提供配置的报红联系人");
  check(down.approvalMetric === "0", "已连接的空审批队列应显示 0");

  const member = await show("member", runtime, approvals);
  check(!member.links.includes("#/system?tab=runtime"), "成员不应出现无法进入的详情链接");

  const detail = await show("super", runtime, approvals, "/system?tab=runtime");
  check(detail.groups.join(",") === "3" && detail.impact === "3", "同一依据的三个 Bot 应归并为一组并保留各 Bot 的记录");

  const uncertain = await show("super", { ...runtime, wired: false }, { ...approvals, wired: false });
  check(uncertain.approvalMetric === "—", "审批数据未接入不能显示为 0");

  const interrupted = await show("super", { ...runtime, gateway: "", error: "观测中断", bots: [] }, approvals, "/system?tab=runtime");
  check(interrupted.text.includes("观测中断") && !interrupted.text.includes("网关不可用"), "探针报错时不能推断网关故障");
} finally {
  // All fixture scripts have been unregistered. Inspect the unpatched origin again.
  await page.goto(base + "/?regression-finished=" + Date.now());
  const finalRole = await page.evaluate(() => localStorage.getItem("anc.role"));
  check(finalRole === savedRole, "浏览器原有演示身份必须保持不变");
  await task.finish({ keep: [] });
}
if (failures.length) throw Error(failures.join("\n"));
console.log("总览及运行详情通过 5 组状态回归。");
