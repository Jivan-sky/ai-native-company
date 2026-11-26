import type { Data, Kid, RuntimeBot } from "../core/types";
import { el } from "../core/dom";
import { icon } from "../core/icons";
import { runState } from "../ui/status";

function botGroups(bots: RuntimeBot[]): HTMLElement[] {
  // 一条探针依据可影响多个项目；仅在状态和依据相同的情况下合并。
  const groups = new Map<string, { state: string; why: string; projects: string[] }>();
  for (const bot of bots) {
    const key = JSON.stringify([bot.state, bot.why]);
    const group = groups.get(key);
    if (group) group.projects.push(bot.project);
    else groups.set(key, { state: bot.state, why: bot.why, projects: [bot.project] });
  }
  const priority: Record<string, number> = { fail: 0, warn: 1, unwired: 2, ok: 3 };
  return Array.from(groups.values())
    .sort((a, b) => (priority[a.state] ?? 2) - (priority[b.state] ?? 2))
    .map((group) => {
      const state = runState(group.state);
      return el("li", { class: "rd-group" },
        el("div", { class: "rd-group-state" }, el("span", { class: state.dot }), state.label),
        el("div", { class: "rd-group-detail" },
          el("p", {}, group.why || "探针未提供依据。"),
          el("ul", { class: "rd-projects", "aria-label": "涉及的 Bot" },
            ...group.projects.map((name) => el("li", {}, name || "名称未提供")))),
        el("span", { class: "rd-count" }, group.projects.length + " 个 Bot"));
    });
}

export function renderRuntime(d: Data): Kid[] {
  const r = d.runtime;
  if (!r?.wired) {
    return [el("section", { class: "rd-page rd-unavailable" },
      el("h2", {}, r ? "运行探针尚未接入" : "运行数据暂不可读"),
      el("p", {}, r?.error || d.runtimeErr || "服务尚未提供运行态数据。"),
      r ? el("code", {}, "anc board serve <vault> --data <data 目录>") : "")];
  }

  const gateway = r.error ? "" : r.gateway;
  const gatewayTitle = gateway === "down" ? "网关不可用" : gateway === "up" ? "网关已连接" : "网关状态待确认";
  const explanation = r.error || r.gateway_why || (gateway === "up" ? "探针已连接到网关的本地 socket。" : "探针未返回连接依据。");
  const observed = !r.error && Array.isArray(r.bots);
  const failed = observed ? r.bots.filter((bot) => bot.state === "fail").length : null;
  const contacts = r.handlers?.length ? r.handlers.join("、") : "未配置";
  const evidence = el("section", { class: "rd-evidence" },
    el("div", { class: "ov-section-head" }, el("h2", {}, "Bot 观测依据"),
      observed ? el("span", {}, r.bots.length + " 个观测对象") : ""));
  if (!observed) evidence.append(el("p", { class: "ov-empty" }, "探针本次未返回可用的 Bot 观测结果。"));
  else if (!r.bots.length) evidence.append(el("p", { class: "ov-empty" }, "配置中尚无可观测的 Bot。"));
  else evidence.append(el("ul", { class: "rd-groups" }, ...botGroups(r.bots)));

  return [el("div", { class: "rd-page" },
    el("div", { class: "rd-summary" },
      el("section", { class: "rd-gateway" + (gateway === "down" ? " is-alert" : "") },
        el("div", { class: "rd-gateway-label" }, icon("gateway", 17), "网关探针"),
        el("h2", {}, gatewayTitle), el("p", {}, explanation)),
      el("section", { class: "rd-contacts" }, el("h2", {}, "报红联系人"),
        el("strong", {}, contacts),
        el("p", {}, r.handlers?.length ? "来源于组织管理员配置；接手情况由人工确认。" : r.handler_why || "组织配置未提供报红联系人。"),
        failed === null ? "" : el("div", { class: "rd-impact" }, "异常 Bot", el("strong", {}, String(failed))))),
    evidence,
    r.extras?.length ? el("section", { class: "rd-extras" },
      el("div", { class: "ov-section-head" }, el("h2", {}, "配置外的会话记录"), el("span", {}, r.extras.length + " 条")),
      el("ul", {}, ...r.extras.map((extra) => el("li", {}, extra)))) : "",
    el("p", { class: "rd-note" }, icon("shield", 16),
      "只读观测取自网关连接和已记录的会话。验证此刻能否回复、联系处理人及恢复服务均由人工完成。"))];
}
