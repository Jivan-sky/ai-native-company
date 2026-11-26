// /next 的总览与审计和完整看板共用 /api/*，静态资源随 Go 二进制分发。
import { StrictMode, useEffect, useState } from "react";
import { createRoot } from "react-dom/client";
import { Alert, Button, ConfigProvider, Grid, Input, Menu, Statistic, Table, Tag, theme } from "antd";
import zhCN from "antd/locale/zh_CN";
import type { ColumnsType } from "antd/es/table";
import "./board.css";
import "../../boardui/src/styles/overview-focus.css";

type Member = { disabled: boolean; domains: string[] };
type Domain = { slug: string; name: string; what: string };
type Board = { company: { name: string }; members: Member[]; domains: Domain[]; projects: { domain: string }[]; agents: { domain: string }[] };
type Pending = { id: string; title: string; who: string; to: string };
type Approvals = { wired: boolean; count: number; pending: Pending[]; why?: string };
type Timeline = { wired: boolean; total: number; cases: { key: string; title: string; last_at: string }[] };
type Runtime = { wired: boolean; gateway: string; gateway_why?: string; handlers?: string[]; bots: { state: string }[] };
type AuditRow = { id: string; at: string; actor: string; action: string; object: string; result: string; band?: string; why?: string; src?: string };
type Audit = { wired: boolean; total: number; records: AuditRow[]; bands?: Record<string, number> };
type Read<T> = { data?: T; error?: string };
type OverviewData = { board: Read<Board>; approvals: Read<Approvals>; timeline: Read<Timeline>; runtime: Read<Runtime> };

async function read<T>(url: string): Promise<Read<T>> {
  try {
    const response = await fetch(url);
    const data = await response.json();
    if (!response.ok || data.error) return { error: data.error || data.why || `HTTP ${response.status}` };
    return { data };
  } catch (e) {
    return { error: "无法读取看板服务：" + String(e) };
  }
}

function useRead<T>(request: () => Promise<T>) {
  const [data, setData] = useState<T>();
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    let active = true;
    request().then(value => { if (active) setData(value); });
    return () => { active = false; };
  }, [request, attempt]);
  return { data, retry: () => setAttempt(n => n + 1) };
}

async function readOverview(): Promise<OverviewData> {
  const [board, approvals, timeline, runtime] = await Promise.all([
    read<Board>("/api/board"), read<Approvals>("/api/approvals"),
    read<Timeline>("/api/timeline?limit=50"), read<Runtime>("/api/runtime"),
  ]);
  return { board, approvals, timeline, runtime };
}
const readAudit = () => read<Audit>("/api/audit?limit=500");

function message(error: string, retry: () => void) {
  return <Alert type="error" showIcon title={error} action={<Button size="small" onClick={retry}>重试</Button>} />;
}

function Arrow() { return <span className="next-arrow" aria-hidden="true">↗</span>; }

function Overview() {
  const { data, retry } = useRead(readOverview);
  const b = data?.board.data, ap = data?.approvals.data, tl = data?.timeline.data, rt = data?.runtime.data;
  const failures = rt?.bots?.filter(bot => bot.state === "fail").length ?? 0;
  const showSignal = Boolean(rt?.wired && (rt.gateway === "down" || failures > 0));
  const runtimeTitle = !data ? "正在读取运行状态" : data.runtime.error ? "运行状态暂不可读" : !rt?.wired ? "运行状态未接入" :
    rt.gateway === "down" ? "网关离线" : rt.gateway === "up" ? "网关在线" : "网关状态未知";
  const runtimeDetail = rt?.wired ? (failures ? `${failures} 个机器人运行异常` : `已观测 ${rt.bots?.length ?? 0} 个机器人`) : null;
  const stats = [
    ["待批事项", ap?.wired ? ap.count : "—", "/#/approvals"],
    ["业务模块", b?.domains?.length ?? "—", "/#/org?tab=domains"],
    ["项目", b?.projects?.length ?? "—", "/#/projects"],
    ["在册成员", b?.members?.filter(m => !m.disabled).length ?? "—", "/#/org?tab=members"],
  ] as const;
  return <div className="next-overview">
    <header className="next-pagehead"><h1>组织总览</h1><span>{b?.company.name}</span></header>
    {data?.board.error && message(data.board.error, retry)}
    <div className="next-stage">
    <section className="ov-hero" aria-label="运行与连接" data-fault={showSignal}>
      <div className="ov-scene" aria-hidden="true" />
      <div className="ov-hero-body">
        <div className={"ov-signal " + (showSignal ? "alert" : rt?.wired ? "normal" : "quiet")}>运行与连接</div>
        <h2>{runtimeTitle}</h2>
        {(data?.runtime.error || runtimeDetail) && <p>{data?.runtime.error || runtimeDetail}</p>}
        <a className="ov-primary" href="/#/system?tab=runtime">查看运行依据 <span aria-hidden="true">→</span></a>
      </div>
      {rt?.wired && (rt.gateway_why || showSignal) && <dl className="ov-hero-facts">
        {rt.gateway_why && <div><dt>探针依据</dt><dd>{rt.gateway_why}</dd></div>}
        {showSignal && <div><dt>报红联系人</dt><dd>{rt.handlers?.join("、") || "未配置"}</dd></div>}
      </dl>}
    </section>
    <section className="next-register"><h2>组织概况</h2><div className="next-stats">
      {stats.map(([title, value, href]) => <a key={title} href={href}><Statistic title={title} value={value} /><Arrow /></a>)}
    </div></section>
    </div>
    <section className="next-section">
      <div className="next-section-head"><h3>业务模块</h3><a href="/#/org?tab=domains">查看业务域 <Arrow /></a></div>
      <div className="next-domains">
        {b?.domains?.map(domain => {
          const people = b.members.filter(m => !m.disabled && m.domains?.includes(domain.slug)).length;
          const projects = b.projects.filter(p => p.domain === domain.slug).length;
          const agents = b.agents?.filter(a => a.domain === domain.slug).length ?? "—";
          return <a className="next-domain" key={domain.slug} href={"/#/projects?domain=" + encodeURIComponent(domain.slug)}>
            <div><strong>{domain.name || domain.slug}</strong><p>{domain.what}</p></div>
            <span className="next-domain-facts">{people} 人 <b>·</b> {projects} 项目 <b>·</b> {agents} Agent</span><Arrow />
          </a>;
        })}
        {!b?.domains?.length && <p className="next-empty">{!data ? "正在读取业务模块" : b ? "暂无业务模块" : "业务模块暂不可读"}</p>}
      </div>
    </section>
    <div className="next-panes">
      <section className="next-section">
        <div className="next-section-head"><h3>待批队列</h3><a href="/#/approvals">查看待批 <Arrow /></a></div>
        {data?.approvals.error ? message(data.approvals.error, retry) : ap?.wired && ap.pending?.length ?
          <ul className="next-ledger">{ap.pending.slice(0, 5).map(p => <li key={p.id}>
            <a href="/#/approvals">{p.title || p.id}<small>{[p.who, p.to].filter(Boolean).join(" → ")}</small></a>
          </li>)}</ul> :
          <p className="next-empty">{!data ? "正在读取队列" : ap?.wired ? "暂无待批事项" : ap?.why || "待批队列未接入"}</p>}
      </section>
      <section className="next-section">
        <div className="next-section-head"><h3>最近发生</h3><a href="/#/records?tab=timeline">时间线{tl?.wired ? ` · ${tl.total} 条` : ""} <Arrow /></a></div>
        {data?.timeline.error ? message(data.timeline.error, retry) : tl?.wired && tl.cases?.length ?
          <ul className="next-ledger">{tl.cases.slice(-5).reverse().map(c => <li key={c.key}>
            <a href="/#/records?tab=timeline">{c.title || c.key}<small>{c.last_at?.replace("T", " ").slice(5, 16)}</small></a>
          </li>)}</ul> :
          <p className="next-empty">{!data ? "正在读取活动" : tl?.wired ? "暂无活动记录" : "时间线未接入"}</p>}
      </section>
    </div>
  </div>;
}

const resultLabels: Record<string, string> = { ok: "通过", denied: "被拒", failed: "失败", unknown: "未判定" };
const resultColumn: ColumnsType<AuditRow>[number] = { title: "结果", dataIndex: "result", width: 82,
  render: (v: string, row: AuditRow) => <Tag className="next-result" data-result={row.band || v}>{resultLabels[v] || v || "未记"}</Tag> };
const columns: ColumnsType<AuditRow> = [
  { title: "时间", dataIndex: "at", width: 157, sorter: (a, b) => a.at.localeCompare(b.at),
    render: (at: string) => <time dateTime={at}>{at.replace("T", " ").slice(0, 16)}</time> },
  { title: "谁", dataIndex: "actor", width: 104 },
  { title: "做了什么", dataIndex: "action", width: 115, filters: [{ text: "read", value: "read" }, { text: "invoke", value: "invoke" }], onFilter: (v, r) => r.action === v },
  { title: "对谁", dataIndex: "object", ellipsis: true },
  resultColumn,
  { title: "为什么", dataIndex: "why", ellipsis: true },
  { title: "来源", dataIndex: "src", width: 180, ellipsis: true, render: (v?: string) => v ? <code>{v}</code> : "—" },
];

const compactColumns: ColumnsType<AuditRow> = [
  { title: "行使记录", key: "entry", render: (_, r) => <div className="next-entry">
    <strong>{r.actor || "未记操作者"}</strong><span>{r.action || "动作未提供"}</span>
    <time dateTime={r.at}>{r.at.replace("T", " ").slice(0, 16)}</time>
  </div> }, resultColumn,
];

function AuditPage() {
  const { data: result, retry } = useRead(readAudit);
  const [q, setQ] = useState("");
  const data = result?.data;
  const search = q.trim().toLowerCase();
  const rows = (data?.records ?? []).filter(r => [r.actor, r.action, r.object, r.result, r.why].join(" ").toLowerCase().includes(search));
  const compact = Grid.useBreakpoint().md === false;
  return <section className="next-audit">
    <header className="next-pagehead"><h1>审计流水</h1></header>
    {result?.error ? message(result.error, retry) : <>
      <div className="next-audit-register">
        <div className="next-total">{data?.wired ? <><span>已归集记录</span><strong>{data.total}</strong></> : data ? "审计未接入" : "正在读取记录"}</div>
        {data?.wired && data.bands && <dl className="next-bands" aria-label="全量审计结果">
          {Object.entries(resultLabels).map(([key,label]) => <div key={key} data-result={key}>
            <dt>{label}</dt><dd>{data.bands![key] ?? "—"}</dd>
          </div>)}
        </dl>}
      </div>
      <div className="next-audit-tools"><h2>行使记录</h2>
        <Input.Search aria-label="搜索审计记录" allowClear placeholder="搜索人员、动作、对象或原因" onChange={e => setQ(e.target.value)} />
      </div>
      {data?.wired && data.total > data.records.length && <p className="next-scope">当前载入最新 {data.records.length} 条，搜索范围为已载入记录。</p>}
      <Table<AuditRow> size="middle" rowKey={r => r.src || r.id} columns={compact ? compactColumns : columns} dataSource={rows}
        loading={!result} locale={{emptyText: search ? "没有匹配的审计记录" : data?.wired ? "暂无审计记录" : "审计数据暂不可读"}}
        expandable={compact ? {columnWidth:36, expandedRowRender:r => <dl className="next-entry-detail">
          <dt>对象</dt><dd>{r.object || "未能判定"}</dd><dt>原因</dt><dd>{r.why || "未记"}</dd>
          <dt>来源</dt><dd>{r.src || "未记"}</dd></dl>} : undefined}
        pagination={{ defaultPageSize: 50, showSizeChanger: true, showTotal: t => `共 ${t} 条` }} scroll={compact ? undefined : {x: 1000}} />
    </>}
  </section>;
}

function initialDark() {
  try { return localStorage.getItem("anc.theme") === "dark"; } catch { return false; }
}

function App() {
  const [page, setPage] = useState("overview");
  const [dark, setDark] = useState(initialDark);
  useEffect(() => { document.documentElement.dataset.theme = dark ? "dark" : "light"; }, [dark]);
  function toggleTheme() {
    const next = !dark;
    setDark(next);
    try { localStorage.setItem("anc.theme", next ? "dark" : "light"); } catch { /* 受限存储仍可切换当前页 */ }
  }
  return <ConfigProvider locale={zhCN} theme={{
    algorithm: dark ? theme.darkAlgorithm : theme.defaultAlgorithm,
    token: { colorPrimary:dark?"#e7a47e":"#95471e", colorText:dark?"#eef0e6":"#23322b", colorTextSecondary:dark?"#b9c0b3":"#62685e",
      colorBgContainer:dark?"#263129":"#fcfbf7", colorBorderSecondary:dark?"#414e43":"#dadacf",
      borderRadius:4, fontFamily:'"Helvetica Neue","PingFang SC","Microsoft YaHei",sans-serif' },
    components: { Menu:{ darkItemBg:"transparent", darkItemColor:"#c7c7be", darkItemSelectedBg:"#393b35", darkItemSelectedColor:"#fff5e9" } }
  }}>
    <div className="next-shell">
      <aside className="next-sidebar">
        <a className="next-brand" href="/next" aria-label="ANC 实验看板首页"><i aria-hidden="true" />ANC</a>
        <nav aria-label="实验看板导航"><Menu theme="dark" mode="inline" selectedKeys={[page]} onClick={e => setPage(e.key)}
          items={[{key:"overview",label:"总览"}, {key:"audit",label:"审计"}]} /></nav>
        <a className="next-full" href="/">完整看板 <Arrow /></a>
      </aside>
      <main className="next-main">
        <div className="next-bar"><span>ANC <b>/</b> 实验看板</span>
          <button type="button" aria-label={dark?"切换到浅色":"切换到深色"} onClick={toggleTheme}>
            {dark?"浅色外观":"深色外观"}
          </button>
        </div>
        <div className="next-content">{page==="overview" ? <Overview /> : <AuditPage />}</div>
      </main>
    </div>
  </ConfigProvider>;
}

createRoot(document.getElementById("root")!).render(<StrictMode><App /></StrictMode>);
