import type { Data, Kid, RuntimeBot, RuntimeView } from "../core/types";
import { el } from "../core/dom";
import { icon } from "../core/icons";
import { runState } from "../ui/status";

const priority: Record<string, number> = { fail: 0, warn: 1, unwired: 2, ok: 3 };
const shortState: Record<string, string> = {
  fail: "需介入", warn: "待观测", unwired: "未接凭据", ok: "近期回过话",
};

function botGroups(bots: RuntimeBot[], evidence: Map<RuntimeBot, HTMLElement>): HTMLElement[] {
  // 相同状态可能有不同原因，按探针原文归组，不能只看颜色。
  const groups = new Map<string, RuntimeBot[]>();
  for (const bot of bots) {
    const key = JSON.stringify([bot.state, bot.why]);
    const group = groups.get(key);
    if (group) group.push(bot);
    else groups.set(key, [bot]);
  }
  return Array.from(groups.values()).map((group, i) => {
    const first = group[0]!;
    const state = runState(first.state);
    const row = el("li", { class: "rd-group diag-proof", id: "diag-observation-" + i, tabindex: "-1" },
      el("div", { class: "diag-proof-head" },
        el("span", { class: "diag-proof-state" }, el("i", { class: state.dot, "aria-hidden": "true" }), state.label),
        el("span", { class: "diag-quantity" }, group.length + " 个 Bot")),
      el("p", {}, first.why || "探针未提供依据。"),
      el("ul", { class: "rd-projects diag-projects", "aria-label": "涉及的 Bot" },
        ...group.map((bot) => el("li", {}, bot.project || "名称未提供"))));
    for (const bot of group) evidence.set(bot, row);
    return row;
  });
}

function botEndpoint(bot: RuntimeBot, target: HTMLElement): HTMLElement {
  const name = bot.project || "名称未提供";
  const status = shortState[bot.state] || runState(bot.state).label;
  const button = el("button", {
    class: "diag-endpoint", type: "button", "aria-label": name + "，" + status + "，查看探针依据",
    "aria-controls": target.id, title: "查看 " + name + " 的探针依据",
  }, el("code", {}, name), el("span", { class: "diag-line-state" }, status, icon("arrow", 12)));
  button.addEventListener("click", () => {
    target.focus({ preventScroll: true });
    target.scrollIntoView({ block: "nearest" });
  });
  return el("li", { "data-state": bot.state }, button);
}

function connectionMap(gateway: string, bots: RuntimeBot[] | null, evidence: Map<RuntimeBot, HTMLElement>): HTMLElement {
  const sample = bots?.slice(0, 4) ?? [];
  const cabinet = el("div", { class: "diag-node", "aria-hidden": "true" },
    el("div", { class: "diag-cabinet" },
      el("i", { class: "diag-vents" }), el("i", { class: "diag-port" }), el("i", { class: "diag-led" })),
    el("span", {}, "网关"));
  return el("figure", { class: "diag-map", "data-gateway": gateway },
    el("figcaption", {}, "网关与 Bot 连接关系"),
    sample.length ? el("div", { class: "diag-wiring" }, cabinet,
      el("ul", { class: "diag-tree", "aria-label": "网关配置中的 Bot 及探针状态" },
        ...sample.map((bot) => botEndpoint(bot, evidence.get(bot)!)))) :
      el("div", { class: "diag-no-lines" }, cabinet,
        el("span", {}, bots ? "配置中尚无 Bot" : "Bot 观测数据暂缺")),
    bots && bots.length > sample.length ? el("p", { class: "diag-overflow" },
      "其余 " + (bots.length - sample.length) + " 个 Bot 见下方观测依据") : "");
}

function handoff(r: RuntimeView): HTMLElement {
  const contacts = r.handlers ?? [];
  return el("aside", { class: "diag-handoff", "aria-labelledby": "diag-contact-title" },
    el("header", { class: "diag-subhead" }, icon("users", 17), el("h2", { id: "diag-contact-title" }, "报红联系人")),
    contacts.length ? el("ul", { class: "diag-people" }, ...contacts.map((name) => el("li", {}, name))) :
      el("p", { class: "diag-no-contact" }, r.handler_why || "组织配置未提供联系人。"),
    contacts.length ? el("p", { class: "diag-muted" }, "联系人来自组织管理员配置，接手情况需人工确认。") : "");
}

export function renderRuntime(d: Data): Kid[] {
  const r = d.runtime;
  if (!r?.wired) {
    return [el("section", { class: "rd-page diag-unavailable" },
      icon("gateway", 25),
      el("h2", {}, r ? "运行探针尚未接入" : "运行数据暂不可读"),
      el("p", {}, r?.error || d.runtimeErr || "服务尚未提供运行态数据。"),
      r && !r.error ? el("code", {}, "anc board serve <vault> --data <data 目录>") : "")];
  }

  const gateway = !r.error && (r.gateway === "down" || r.gateway === "up") ? r.gateway : "unknown";
  const gatewayTitle = { down: "网关不可用", up: "网关已连接", unknown: "网关状态待确认" }[gateway];
  const explanation = r.error || r.gateway_why || (gateway === "up" ? "探针已连接到网关的本地 socket。" : "探针未返回连接依据。");
  const bots = !r.error && Array.isArray(r.bots)
    ? [...r.bots].sort((a, b) => (priority[a.state] ?? 2) - (priority[b.state] ?? 2)) : null;
  const failed = bots?.filter((bot) => bot.state === "fail").length;
  const evidenceByBot = new Map<RuntimeBot, HTMLElement>();
  const evidence = el("section", { class: "diag-evidence", "aria-labelledby": "diag-evidence-title" },
    el("header", { class: "diag-subhead" }, icon("pulse", 17), el("h2", { id: "diag-evidence-title" }, "探针依据")));
  evidence.append(el("div", { class: "diag-socket" },
    el("span", {}, "网关连接"), el("p", {}, explanation)));
  if (bots?.length) evidence.append(el("ul", { class: "rd-groups diag-proofs", "aria-label": "Bot 观测依据" }, ...botGroups(bots, evidenceByBot)));
  else evidence.append(el("p", { class: "diag-empty" },
    bots ? "配置中尚无可观测的 Bot。" : "探针本次未返回可用的 Bot 观测结果。"));

  return [el("div", { class: "rd-page diag-page" },
    el("section", { class: "diag-stage", "data-gateway": gateway, "aria-labelledby": "diag-status-title" },
      el("div", { class: "diag-summary" },
        el("div", { class: "diag-kicker" }, el("i", { "aria-hidden": "true" }), "网关探针"),
        el("h2", { class: "diag-gateway-name", id: "diag-status-title" }, gatewayTitle),
        el("div", { class: "diag-impact-pair" },
          el("div", { class: "rd-impact diag-impact" }, el("span", {}, "需介入的 Bot"), el("strong", {}, String(failed ?? "—"))),
          el("div", { class: "diag-impact" }, el("span", {}, "观测 Bot 总数"), el("strong", {}, String(bots?.length ?? "—"))))),
      connectionMap(gateway, bots, evidenceByBot)),
    el("div", { class: "diag-details" }, evidence, handoff(r)),
    r.extras?.length ? el("section", { class: "diag-extras" },
      el("header", { class: "diag-subhead" }, icon("layers", 17), el("h2", {}, "配置外的会话记录"),
        el("span", { class: "diag-quantity" }, r.extras.length + " 条")),
      el("ul", {}, ...r.extras.map((extra) => el("li", {}, extra)))) : "",
    el("footer", { class: "diag-source" }, icon("shield", 14),
      el("span", {}, "依据来自网关连接和已记录的会话。实时回复能力需人工验证。"),
      el("a", { href: "/api/runtime", target: "_blank", rel: "noopener", "aria-label": "查看探针原始快照，在新标签页打开" }, "原始快照", icon("arrow", 14))))];
}
