import type { BoardView, Data, Kid, RuntimeView } from "../core/types";
import { el } from "../core/dom";
import { icon } from "../core/icons";
import { metricButton } from "../core/metrics";
import { reload } from "../core/refresh";
import { allowed, currentRole } from "../core/roles";
import type { Role } from "../core/roles";
import { openDrawer } from "../ui/drawer";

const runtimeHref = "#/system?tab=runtime";
const localClock = new Intl.DateTimeFormat("zh-CN", {
  year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit",
  hour12: false, timeZoneName: "short",
});

function timestamp(iso: string | undefined): HTMLElement {
  const date = new Date(iso ?? "");
  if (Number.isNaN(date.getTime())) return el("span", {}, "时间未提供");
  return el("time", { datetime: date.toISOString() }, localClock.format(date));
}

type Focus = {
  label: string; title: string; detail: string; tone?: "alert" | "quiet";
  action: string; href?: string; activate?: () => void;
  facts?: { label: string; value: string }[];
};

function runtimeAvailable(r: RuntimeView | null): r is RuntimeView {
  return Boolean(r?.wired && !r.error && Array.isArray(r.bots));
}

function inspection(d: Data): void {
  const findings = [...d.issues.fatal, ...d.issues.warn];
  openDrawer({ eyebrow: "组织校验", title: "校验依据", sub: d.board?.company?.name ?? "",
    body: findings.map((item) => el("div", { class: "ov-finding" },
      el("strong", {}, item.msg || item.rule), el("div", {}, [item.where, item.level].filter(Boolean).join(" · ")))) });
}

function focusOf(d: Data, role: Role, queue: number | null, failed: number | null): Focus {
  const approvalAction = { action: "查看审批队列", href: "#/approvals" };
  const runtimeAction = { action: "查看故障依据", href: runtimeHref };
  const r = d.runtime;
  if (!d.board || d.err) return { label: "组织数据", title: "组织数据暂不可读",
    detail: d.err || "组织快照尚未返回。", tone: "quiet", action: "重新读取", activate: () => reload(true) };
  if (d.issues.fatal.length) return { label: "组织校验", title: "组织数据需要修正",
    detail: `${d.issues.fatal.length} 处阻断项会影响数据写入。`, tone: "alert",
    action: "查看校验依据", activate: () => inspection(d) };
  if (allowed(role, "system") && runtimeAvailable(r) && (r.gateway === "down" || (failed ?? 0) > 0)) {
    const contact = r.handlers?.length ? r.handlers.join("、") : "未配置";
    const down = r.gateway === "down";
    return { label: "运行告警", title: down ? "网关不可用" : "Bot 运行异常",
      detail: down && !failed ? "网关探针未连接成功。" : `${failed} 个 Bot 受影响`,
      facts: [
        ...(down && r.gateway_why ? [{ label: "探针依据", value: r.gateway_why }] : []),
        { label: "报红联系人", value: contact },
      ], tone: "alert", ...runtimeAction };
  }
  if (queue !== null && queue > 0) return { label: "审批队列", title: `${queue} 件提案待审批`,
    detail: d.approvals?.pending[0]?.title || "打开队列查看提案内容与审批岗位。", ...approvalAction };
  if (d.issues.warn.length) return { label: "组织校验", title: "组织数据有校验提醒",
    detail: `${d.issues.warn.length} 处记录需要核对。`, action: "查看校验依据", activate: () => inspection(d) };
  if (queue === null) return { label: "审批队列", title: "审批状态待确认",
    detail: d.approvals?.error || d.approvals?.why || d.approvalsErr || "审批队列未接入。", tone: "quiet", ...approvalAction };
  if (allowed(role, "system") && !runtimeAvailable(r)) return { label: "运行观测", title: "运行状态待确认",
    detail: d.runtime?.error || d.runtimeErr || "运行探针尚未接入。", tone: "quiet", action: "查看运行观测", href: runtimeHref };
  if (d.issues.error) return { label: "组织校验", title: "校验结果待确认", detail: d.issues.error,
    tone: "quiet", action: "重新读取", activate: () => reload(true) };
  return { label: "审批队列", title: "审批队列为空", detail: "本次读取没有等待审批的提案。", ...approvalAction };
}

function focusPanel(focus: Focus): HTMLElement {
  const action = focus.href
    ? el("a", { class: "ov-primary", href: focus.href }, focus.action, icon("arrow", 16))
    : el("button", { class: "ov-primary", type: "button" }, focus.action, icon("arrow", 16));
  if (focus.activate) action.addEventListener("click", focus.activate);
  const showSignal = focus.tone === "alert" && focus.href === runtimeHref;
  return el("section", { class: "ov-hero", "data-fault": String(showSignal), "aria-label": focus.label },
    el("div", { class: "ov-scene", "aria-hidden": "true" }),
    el("div", { class: "ov-hero-body" },
      el("div", { class: "ov-signal " + (focus.tone ?? "normal") }, focus.label),
      el("h2", {}, focus.title), el("p", {}, focus.detail), action),
    focus.facts?.length ? el("dl", { class: "ov-hero-facts" },
      ...focus.facts.map(fact => el("div", {}, el("dt", {}, fact.label), el("dd", {}, fact.value)))) : "");
}

function stat(label: string, count: number | null, glyph: string, metric?: string, emphasize = false): HTMLElement {
  const shown = count === null ? "—" : count.toLocaleString("zh-CN");
  return el("div", { class: "ov-stat" + (emphasize ? " is-alert" : "") },
    el("dt", {}, icon(glyph, 16), label),
    el("dd", { title: count === null ? "数据未提供" : shown },
      metric ? metricButton(metric, shown) : shown));
}

function moduleList(b: BoardView | null): HTMLElement {
  const head = el("div", { class: "ov-section-head" }, el("h2", {}, "业务模块"),
    b ? el("span", {}, b.domains.length.toLocaleString("zh-CN") + " 个模块") : "");
  const section = el("section", { class: "ov-section" }, head);
  if (!b || !b.domains.length) {
    section.append(el("p", { class: "ov-empty" }, b ? "尚未登记业务模块。" : "业务模块数据暂不可读。"));
    return section;
  }
  const counts = new Map(b.domains.map((dom) => [dom.slug, { members: 0, projects: 0, agents: 0 }]));
  for (const member of b.members) {
    if (!member.disabled) for (const slug of new Set(member.domains ?? [])) {
      const row = counts.get(slug);
      if (row) row.members++;
    }
  }
  for (const project of b.projects) {
    const row = counts.get(project.domain);
    if (row) row.projects++;
  }
  for (const agent of b.agents ?? []) {
    const row = counts.get(agent.domain);
    if (row) row.agents++;
  }
  for (const dom of b.domains) {
    const row = counts.get(dom.slug)!;
    section.append(el("a", { class: "ov-module", href: "#/projects?domain=" + encodeURIComponent(dom.slug) },
      el("span", { class: "ov-module-icon" }, icon("layers", 21)),
      el("span", { class: "ov-module-name" }, el("strong", {}, dom.name || dom.slug),
        dom.what ? el("small", {}, dom.what) : ""),
      el("span", { class: "ov-module-counts" },
        el("span", {}, el("b", {}, String(row.members)), " 人"),
        el("span", {}, el("b", {}, String(row.projects)), " 项目"),
        el("span", {}, el("b", {}, b.agents ? String(row.agents) : "—"), " Agent")),
      icon("arrow", 16)));
  }
  return section;
}

function recentRecords(d: Data): HTMLElement {
  const section = el("section", { class: "ov-section" }, el("div", { class: "ov-section-head" },
    el("h2", {}, "最近审计记录"), el("a", { class: "ov-text-link", href: "#/audit" }, "查看全部", icon("arrow", 14))));
  if (!d.audit?.wired || d.audit.error || !d.audit.records.length) {
    const message = !d.audit?.wired || d.audit.error ? "审计记录暂不可读。" : "尚无审计记录。";
    section.append(el("p", { class: "ov-empty" }, icon("clock", 17), message));
    return section;
  }
  for (const record of d.audit.records.slice(0, 3)) {
    section.append(el("div", { class: "ov-record" }, el("div", {}, el("strong", {}, record.actor || "未记操作者"),
      el("span", {}, record.action || "动作未提供")), timestamp(record.at),
      el("span", { class: "ov-result" }, record.result || "结果未提供")));
  }
  return section;
}

function approvalPreview(d: Data, queue: number | null): Kid {
  if (!queue || !d.approvals?.pending.length) return "";
  return el("section", { class: "ov-section ov-approvals" },
    el("div", { class: "ov-section-head" }, el("h2", {}, "待审批提案"),
      el("a", { class: "ov-text-link", href: "#/approvals" }, "进入队列", icon("arrow", 14))),
    ...d.approvals.pending.slice(0, 3).map((item) => el("div", { class: "ov-proposal" },
      el("strong", {}, item.title || item.id), el("span", {}, item.who))));
}

function directory(role: Role, b: BoardView | null): HTMLElement {
  const items = [
    { id: "members", label: "成员与 Agent", count: b?.members.length },
    { id: "domains", label: "业务域", count: b?.domains.length },
    { id: "projects", label: "项目", count: b?.projects.length },
    { id: "data", label: "数据" }, { id: "run", label: "作业", href: "#/run?tab=jobs" },
    { id: "cases", label: "卡点" }, { id: "audit", label: "审计" }, { id: "timeline", label: "时间线" },
  ];
  return el("nav", { class: "ov-directory", "aria-label": "工作区快捷入口" },
    ...items.filter((item) => allowed(role, item.id)).map((item) =>
      el("a", { href: item.href ?? "#/" + item.id }, item.label,
        item.count === undefined ? "" : el("span", {}, String(item.count)), icon("arrow", 12))));
}

export function renderOverviewV2(d: Data): Kid[] {
  const role = currentRole();
  const b = d.board;
  const queue = d.approvals?.wired && !d.approvals.error ? d.approvals.count ?? null : null;
  const failed = runtimeAvailable(d.runtime) ? d.runtime.bots.filter((bot) => bot.state === "fail").length : null;
  const focus = focusOf(d, role, queue, failed);
  const canSeeRuntime = allowed(role, "system");
  return [el("div", { class: "ov-workspace" },
    el("header", { class: "ov-dateline" }, el("strong", {}, icon("building", 15), b?.company?.name || "组织"),
      el("span", {}, icon("clock", 13), "快照更新 ", timestamp(b?.generated_at))),
    el("div", { class: "ov-stage" }, focusPanel(focus),
      el("section", { class: "ov-register" }, el("h2", {}, "组织概况"),
        el("dl", {},
          stat("待审批", queue, "check", "pending"), stat("业务模块", b?.domains.length ?? null, "layers"),
          stat("在办项目", b?.projects.length ?? null, "box", "projects"),
          canSeeRuntime ? stat("异常 Bot", failed, "pulse", "bot-red", (failed ?? 0) > 0) : ""))),
    approvalPreview(d, queue),
    canSeeRuntime && failed && focus.href !== runtimeHref
      ? el("a", { class: "ov-secondary-alert", href: runtimeHref }, icon("alert", 16),
        `${failed} 个 Bot 运行异常`, el("span", {}, "查看故障依据"), icon("arrow", 14)) : "",
    el("div", { class: "ov-lower" }, moduleList(b), allowed(role, "audit") ? recentRecords(d) : ""),
    directory(role, b))];
}
