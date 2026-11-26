import type { Kid } from "../core/types";
import { el, section } from "../core/dom";
import { PAGES } from "../router";
import { ROLES, allowed, currentRole, setRole, type Role } from "../core/roles";

// 设置 / 团队 —— 回答一个到现在都没答案的问题：**「超管到底能做什么，管理员呢？」**
//
// 这一页不新造权限：角色表、页面可见性、当前身份全部读现成的（core/roles.ts）。
// 图是**算出来的**（对每一页问 allowed(role, page)），不是手写的表 ——
// 手写的那份三个月后一定和代码不一致，而"角色能干什么"恰恰是最不能漂的东西。
//
// 后端还没有鉴权（角色存在这台浏览器里）。这句话必须写在这一页上，
// 否则读者会把这张表当成真实权限 —— 那是比没有权限更危险的错觉。

export function renderTeam(): Kid[] {
  const out: Kid[] = [];
  const me = currentRole();

  out.push(section("演示身份", "选择角色，预览该角色在这台浏览器能看到的页面。",
    el("div", { class: "roles" },
      ...ROLES.map((r) => {
        const on = r.id === me;
        const b = el("button", {
          class: "role-card" + (on ? " on" : ""), type: "button",
          "aria-pressed": on ? "true" : "false",
        },
          el("b", {}, r.label),
          el("span", { class: "note" }, r.note),
          on ? el("span", { class: "badge" }, "当前") : "");
        b.addEventListener("click", () => { setRole(r.id as Role); location.reload(); });
        return b;
      }))));

  // 权限矩阵：行是页面，列是四个角色。格子是算出来的。
  const head = el("tr", {},
    el("th", {}, "页面"),
    ...ROLES.map((r) => el("th", { class: "c" }, r.label)));
  const rows = PAGES.map((p) => el("tr", {},
    el("th", { scope: "row" }, p.label),
    ...ROLES.map((r) => el("td", { class: "c" },
      allowed(r.id as Role, p.id)
        ? el("span", { class: "yes", "aria-label": "可见", title: "可见" }, "✓")
        : el("span", { class: "no", "aria-label": "不可见", title: "不可见" }, "—")))));
  out.push(section("页面可见范围", "✓ 可见　— 不可见",
    el("div", { class: "matrix-scroll" }, el("table", { class: "matrix" }, el("thead", {}, head), el("tbody", {}, ...rows)))));

  out.push(section("成员与操作权限", "",
    el("ul", { class: "gap-list" },
      el("li", {}, "演示身份保存在当前浏览器，仅用于界面预览。切换角色不会更改后端权限。"),
      el("li", {}, "签发、撤回和配置变更的权限记录在能力表中。"),
      el("li", {}, "增删成员或调整岗位，请更新组织资料库中的成员档案。"))));

  return out;
}
