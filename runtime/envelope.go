package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"anc/internal/audit"
	"anc/internal/envelope"
	"anc/internal/hot"
	"anc/internal/mcp"
	"anc/internal/org"
	"anc/internal/tasksettle"
)

const envelopeUsage = `anc envelope —— 接入面：递进来（信封）+ 要出去（读出口）

出站读出口的用法在 serve 里 —— 它挂在接入面的 MCP 服务端上，工具名 anc_read_context：
只读、按可见范围过滤（自己的域全行 / 别人的域只给「找谁」）、每次调用留一条痕进 audit。

用法：
  anc envelope check <vault 目录> <信封.json> [--json]
  anc envelope serve <vault 目录> [--addr 127.0.0.1:8791] [--data <data 目录>]
                    起接入面：harness 通过 MCP（streamable HTTP）调 anc_send_envelope 把信封递进来

它答三件事：
  1 结构   读不读得懂（缺 id / ts 不是 RFC3339 / 缺 who → 拒收，退出码 1）
  2 绑定   who / on_behalf_of / scope 指向的东西在真相源里**到底存不存在**
           这一组发现走生效规则表的档位：默认 warn（只回显，不拦）
  3 授权   这封信的（主体，客体）有没有一条 grant 覆盖 —— **只判跨域**
           （没写 scope / 写的是自己那一摊，本来就不通 grant）
           这一条**出厂就是 fatal**（SPEC §6 不变量 1「默认拒」），可以关：
           company.md 的 policy 段写 grant.match.missing = warn|off

三组的档位都在数据里 —— 门禁是数据，不是代码里的 if。看生效档位：anc org check <vault> --rules。

顺带把判据那六问摊出来：谁 / 代谁 / 哪块业务 / 要什么 / 证据在哪 / 要不要人拍。

它**不**做：不发、不写。想看待生效的档位：anc org check <vault> --rules。
`

// envelopeFinding 是发现对外的形状（与 board.Finding 同形）：规则 id / 档位 / 定位 / 文案。
type envelopeFinding struct {
	Rule  string `json:"rule"`
	Level string `json:"level"`
	Where string `json:"where"`
	Msg   string `json:"msg"`
}

type envelopeCheckOut struct {
	OK       bool              `json:"ok"`
	Envelope envelope.Envelope `json:"envelope"`
	Brief    []envelope.Line   `json:"brief"`
	Fatal    []envelopeFinding `json:"fatal"`
	Warn     []envelopeFinding `json:"warn"`
}

func cmdEnvelope(args []string) int {
	if len(args) == 0 {
		fmt.Fprint(os.Stderr, envelopeUsage)
		return 2
	}
	switch args[0] {
	case "check":
		return cmdEnvelopeCheck(args[1:])
	case "serve":
		return cmdEnvelopeServe(args[1:])
	}
	fmt.Fprintf(os.Stderr, "错误：不认识子命令 %q\n\n", args[0])
	fmt.Fprint(os.Stderr, envelopeUsage)
	return 2
}

func cmdEnvelopeCheck(args []string) int {
	fs := flag.NewFlagSet("envelope check", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "出 JSON（默认人读的六问六答）")
	flagArgs, posArgs := splitArgs(args, map[string]bool{"json": true})
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if len(posArgs) != 2 {
		fmt.Fprint(os.Stderr, envelopeUsage)
		return 2
	}
	vault, err := filepath.Abs(posArgs[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 2
	}
	raw, err := os.ReadFile(posArgs[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：读不了信封文件：%v\n", err)
		return 1
	}
	e, err := envelope.Parse(raw)
	if err != nil {
		fmt.Fprintf(os.Stderr, "信封读不懂：%v\n", err)
		return 1
	}
	o, err := org.Load(vault)
	if err != nil {
		// 真相源本身就是红的：绑不了。不编一份绿灯，直接说清去哪儿修。
		fmt.Fprintf(os.Stderr, "真相源加载失败：%v\n先修 org：anc org check %s\n", err, vault)
		return 1
	}
	issues := envelope.Bind(o, e, o.Policy)
	// 授权那一组与绑定同源：同一个 vault、同一个信封、同一份规则表。
	// 两个子命令（check / serve）走的是同一支 —— 不存在「查得出、拦不住」那种两套判法。
	gated, _ := envelope.Gate(o, e, o.Policy)
	issues = append(issues, gated...)
	fatal, warn := splitIssues(issues)

	if *asJSON {
		out := envelopeCheckOut{
			OK: len(fatal) == 0, Envelope: e, Brief: e.Brief(),
			Fatal: toEnvelopeFindings(fatal), Warn: toEnvelopeFindings(warn),
		}
		b, err := json.MarshalIndent(out, "", "  ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "错误：序列化失败：%v\n", err)
			return 1
		}
		fmt.Println(string(b))
	} else {
		printEnvelopeCheck(e, fatal, warn)
	}
	if len(fatal) > 0 {
		return 1
	}
	return 0
}

func printEnvelopeCheck(e envelope.Envelope, fatal, warn []org.Issue) {
	fmt.Printf("信封 %s  ·  %s\n\n", e.ID, e.TS)
	for _, l := range e.Brief() {
		fmt.Printf("  %s %s\n", padRight(l.Q, 14), l.A)
	}
	fmt.Println()
	if len(fatal) == 0 && len(warn) == 0 {
		fmt.Println("判定：0 项发现（生效档位看 `anc org check <vault> --rules`）")
		return
	}
	fmt.Printf("判定：%d 项红 / %d 项非红档发现\n", len(fatal), len(warn))
	for _, i := range fatal {
		fmt.Printf("  🔴 [%s] %s\n", i.Rule, i.Msg)
	}
	for _, i := range warn {
		fmt.Printf("  🟡 [%s] %s\n", i.Rule, i.Msg)
	}
	if len(fatal) == 0 {
		fmt.Println("  （全是非红档：不拦，但请过目 —— 想提红就写进 company.md 的 policy 段）")
	}
}

func splitIssues(issues []org.Issue) (fatal, warn []org.Issue) {
	for _, i := range issues {
		if i.Level == org.LevelFatal {
			fatal = append(fatal, i)
		} else {
			warn = append(warn, i)
		}
	}
	return fatal, warn
}

func toEnvelopeFindings(in []org.Issue) []envelopeFinding {
	out := make([]envelopeFinding, 0, len(in))
	for _, i := range in {
		out = append(out, envelopeFinding{Rule: i.Rule, Level: string(i.Level), Where: i.Where, Msg: i.Msg})
	}
	return out
}

// ---------- 接入面：MCP 入口（anc envelope serve） ----------

const envelopeServeUsage = `anc envelope serve —— 起 ANC 的接入面（MCP，streamable HTTP）

用法：
  anc envelope serve <vault 目录> [--addr 127.0.0.1:8791] [--data <data 目录>]
                                     [--hot-addr 127.0.0.1:6379] [--hot-prefix anc]
                                     [--agent-stale 2m] [--task-lease 10m]
                                     [--insecure-bind]

harness（Claude Code / Codex / …）通过 MCP 调工具。桥的两半都在这一个入口上：

  入站（agent 递给 ANC）  anc_send_envelope(who, on_behalf_of?, kind?, body, scope_domain?, scope_project?, refs?, needs?)
  出站（agent 向 ANC 要）  anc_read_context(who, on_behalf_of?, domain?)
  检索（agent 找知识）    anc_search(who, q, domain?, limit?)
  取正文（按指针读）      anc_get(who, path)
  心跳（agent 报在线）    anc_agent_heartbeat(who, status?, task_id?, note?)
  任务（pull 模型）       anc_task(action=enqueue|pull|ack|list|settle)
  会话（只记录归属）      anc_session(action=get|rotate, who)

入站服务端做的事，一件不多：
  1 读工具参数 → 拼成一份信封 JSON → **走和线上同一条 Parse**（不给工具路径单开一套校验）
  2 绑真相源（Bind）：who / on_behalf_of / scope 指的东西存不存在
  3 落运行态日志：<data>/envelope/<YYYY-MM>.<who>.jsonl（按 who 分片，append-only）
  4 把「六问六答 + 发现」原样回给 harness

出站（W2 · 只读，一个字都不写回真相源）：
  问「这块业务是什么 / 数据在哪 / 卡住找谁 / 证据在哪」，回一份 JSON。
  可见范围 = render.VisibleDomains（与 persona 段 8 同一把尺子）：自己的域全行，
  别人的域只给「找谁」；要别人的域**拒**，但指路。身份不许自报：解不出 = 这个人不存在。
  每次调用留一条痕进 audit（谁 / 要什么 / 给没给 / 为什么拒）。
  还捎上「派给我的待办」（热层里 to / by 指向你的那些）—— **反向下发**就靠这一块：
  agent 在自己的会话里 pull，ANC 不去插话、不去打断（插话就是打断：上一条还没跑完，
  第二条已经在改前提了）。任务本体住热层（当前值），达标的落 timeline（历史）。
  **热层接不上不编**：报缺说「这一段答不了」，不拿空清单冒充「没人派给你」。

门禁口径（与 envelope check 完全一致，因为走的是同一份规则表、同一支判法）：
  绑定那一组发现默认 warn = **照收**（落盘 + 回话）；被 company.md 的 policy 段提成 fatal 的，
  按 fatal 的定义（阻止落盘）**拒收**：不写信封日志、回 isError=true。
  **授权那一组**（grant.match.missing）出厂就是 fatal：跨域信封没有 grant 覆盖 → 拒收。
  想开就开、想关就关，开关在数据里，不在这段代码里。
  拒也留一条痕：被拒的信封进不了信封日志，所以另落一条 audit（result=denied，SPEC §6 不变量 4）。
  跨域且被授权的那次同样留痕（result=ok）—— 审计不是只记拒绝。

无状态：不发 Mcp-Session-Id、不记会话、不提供 SSE 流 —— 状态在真相源与日志里，不在连接里。

安全口径：默认只绑本机（127.0.0.1）。要给别人用请走 ssh 端口转发；确实要绑非回环地址时
必须显式加 --insecure-bind，否则拒绝启动。

退出：Ctrl-C。
`

// hotLister 只取装配要的那一件事（读一摞当前值）—— 出口不关心 TTL / 认领那一套。
type hotLister interface {
	List() ([]hot.State, error)
}

// agentHeartbeats 是业务 agent 的在线态：写一次心跳、读最后心跳、回新鲜度阈值。
// 与 hotLister 分开：读出口只关心任务，心跳是另一条路径 —— 混成一个接口，
// 会逼着只想要读出口的实现也去做写口。
type agentHeartbeats interface {
	BeatAgent(hot.AgentHeartbeat) (hot.AgentHeartbeat, error)
	GetAgent(string) (hot.AgentHeartbeat, bool, error)
	ListAgents() ([]hot.AgentHeartbeat, error)
	AgentStale() time.Duration
}

// taskQueue 是任务的**拉取式**队列：入队、agent 主动 pull、回执。
// 没有 push / kill / interrupt 方法 —— ANC 不接管 harness 的执行策略。
type taskQueue interface {
	EnqueueTask(hot.TaskSpec) (hot.State, error)
	PullTasks(to string, limit int, lease time.Duration, session string) ([]hot.State, error)
	AckTask(id, who, status, note string) (hot.State, error)
	HandoffTask(id, who string, fence int64, to, note string, refs []string, crossDomain bool) (hot.State, error)
	SubmitTask(id, who string, fence int64, reviewer, accept, note string, refs []string) (hot.State, error)
	VerifyTask(id, who, verdict, note string) (hot.State, error)
	EscalateTask(id, who string, fence int64, to, note string) (hot.State, error)
	List() ([]hot.State, error)
	// Get / DropCAS 是「结账」那一刀：先落 timeline，再按版本把当前值清走。
	Get(id string) (hot.State, bool, error)
	DropCAS(id string, version int64) (bool, error)
}

// envelopeIngress 是接入面本身：一个 vault + 一个 data 目录 + 一个热层 + 一个时钟。
type envelopeIngress struct {
	Vault   string
	DataDir string
	Now     func() time.Time
	// Hot 是热层（「派给我的待办」从这儿来）。nil = 这一块没接上：读出口如实报缺，
	// 不拿空清单冒充「没人派给你」（同 `anc board serve --hot-addr` 的口径）。
	Hot hotLister
	// Agents 是同一个热层的心跳视角。nil = 没接上：心跳工具如实报错，不假装记下了。
	Agents agentHeartbeats
	// Tasks 是任务队列（pull 模型）。nil = 没接上：任务工具如实报错。
	Tasks taskQueue
	// TaskLease 是 pull 走之后的认领租约；0 = hot.DefaultTaskLease。
	TaskLease time.Duration
}

func (g *envelopeIngress) now() time.Time {
	if g.Now != nil {
		return g.Now()
	}
	return time.Now()
}

// srv 装配 MCP 服务端：**桥的两半挂在这一个入口上** —— 递进来（信封）与要出去（读出口）。
// 两个工具都是「一次调用 = 一条痕」，所以 #44「入口唯一性」没被破：多的不是入口，
// 是同一个入口上的第二个动作。
func (g *envelopeIngress) srv() *mcp.Server {
	return &mcp.Server{
		Name: "anc-envelope", Version: version,
		Tools: []mcp.Tool{{
			Name: "anc_send_envelope",
			Description: "把一个信封递给 ANC（接入面）。who 必须是 vault 里真实存在的成员/bot 名 —— " +
				"身份不许自报：解不出来 ANC 会如实报出来（默认只告警、不拦）。" +
				"scope_domain 写**别人的**域 = 跨域：没有 grant 覆盖会**被拒**（数据默认不通，SPEC §6-12）。" +
				"on_behalf_of 写你代谁：member:名字 | role:岗位 | domain:slug，或直接写名字。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"who":           map[string]any{"type": "string", "description": "发件人（vault 里真实存在的成员/bot 名）"},
					"on_behalf_of":  map[string]any{"type": "string", "description": "代谁：member:名字 | role:岗位 | domain:slug，或裸名字"},
					"kind":          map[string]any{"type": "string", "description": "ask / report / notify / ingest / proposal（认不出的照收）"},
					"body":          map[string]any{"type": "string", "description": "正文"},
					"scope_domain":  map[string]any{"type": "string", "description": "哪块业务（domains.md 的 slug）"},
					"scope_project": map[string]any{"type": "string", "description": "哪个项目（projects.md 的 slug）"},
					"refs":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "证据在哪"},
					"needs":         map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "要不要人拍（自由文本）"},
				},
				"required": []string{"who", "body"},
			},
			Call: g.sendEnvelope,
		}, {
			Name: "anc_read_context",
			Description: "向 ANC 要上下文（**只读**）：这块业务是什么、数据在哪、卡住找谁。" +
				"who 必须是 vault 里真实存在的成员名 —— 身份不许自报，解不出 ANC 会说没有这个人。" +
				"domain 可选（domains.md 的 slug）：不写 = 你负责的域；写别人的域会被拒，" +
				"但会告诉你要找谁（数据默认不通，跨域按「找谁」接头）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"who":          map[string]any{"type": "string", "description": "你是谁（vault 里真实存在的成员名）"},
					"on_behalf_of": map[string]any{"type": "string", "description": "可选：你代谁（member:名字 | role:岗位 | domain:slug，或裸名字）"},
					"domain":       map[string]any{"type": "string", "description": "可选：只问这一块业务（domains.md 的 slug）；不写 = 你负责的域"},
				},
				"required": []string{"who"},
			},
			Call: g.readContext,
		}, {
			Name: "anc_search",
			Description: "在 vault 的知识里找（**只读**）：回指针 + 片段，不回整篇正文；取正文用 path 读文件。" +
				"who 必须是 vault 里真实存在的成员名或业务 agent 的 slug —— 可见范围按 org 算：" +
				"成员看自己的域（跨域口径由 company.md 的 access.cross_domain 定），" +
				"业务 agent 只看 agents.md 的 domain。" +
				"查不到就如实说没命中，**不要按训练记忆补**（诚实条款）。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"who":    map[string]any{"type": "string", "description": "你是谁（成员名 / agents.md 的 slug）"},
					"q":      map[string]any{"type": "string", "description": "要查什么（中文 / 英文都行）"},
					"domain": map[string]any{"type": "string", "description": "可选：只问这一块业务（domains.md 的 slug）"},
					"limit":  map[string]any{"type": "integer", "description": "可选：返回几条（默认 8，上限 50）"},
				},
				"required": []string{"who", "q"},
			},
			Call: g.searchKnowledge,
		}, {
			Name: "anc_get",
			Description: "按 anc_search 回话里的 path 取正文（**只读**）。" +
				"path 必须来自索引、且在 who 的可见范围内 —— 看不见就拒，不给半篇冒充全文。" +
				"超过 64 KiB 会显式截断（truncated=true + total_bytes），完整正文回 vault 里看。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"who":  map[string]any{"type": "string", "description": "你是谁（成员名 / agents.md 的 slug）"},
					"path": map[string]any{"type": "string", "description": "anc_search 回话里的 path（vault 相对路径）"},
				},
				"required": []string{"who", "path"},
			},
			Call: g.getDocument,
		}, {
			Name: "anc_agent_heartbeat",
			Description: "业务 agent 报一次心跳（**写当前态**，不是历史）：谁还在线、现在在干什么。" +
				"who 必须是 agents.md 里真实存在的业务 agent（slug 或 name）—— 不存在的身份不收，" +
				"免得看板上多出一个查无此人的幽灵。" +
				"心跳过期不删，按服务端阈值打「不新鲜」标记；看板据此区分「在线」与「最后心跳」。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"who":     map[string]any{"type": "string", "description": "业务 agent 的 slug 或 name（agents.md 里必须存在）"},
					"status":  map[string]any{"type": "string", "description": "可选：running / idle / blocked / failed（认不出的词照收）"},
					"task_id": map[string]any{"type": "string", "description": "可选：当前在做的 task id"},
					"note":    map[string]any{"type": "string", "description": "可选：一句话说明"},
					"session": map[string]any{"type": "string", "description": "可选：当前会话 id（只做归属记录，不控制 harness）"},
				},
				"required": []string{"who"},
			},
			Call: g.agentHeartbeat,
		}, {
			Name: "anc_task",
			Description: "任务队列（**pull 模型**）：ANC 只入队，agent 自己拉；ANC 不 push、不杀会话。" +
				"action=enqueue 由 ANC / 人派活（to 必须是 agents.md 里真实存在的 agent）；" +
				"action=pull 由 agent 拉走交给自己的任务（原子认领，返回 session / intent / version / fence）；" +
				"action=ack 回执（只有被派的人能回；带上 fence，旧持有者写不进来）；" +
				"action=handoff 交接（当前持有者 + fence；root / refs 保留，只换下一手，超过 max_hop 进 blocked）；" +
				"action=submit 交验收（必须有验收口径；提交后放开租约）；" +
				"action=verify 验收（只有提交时写的验收人能判；accepted → done，rejected → 回作者队列）；" +
				"action=escalate 升级卡点（结果进 blocked，to 必须是具体的人 / agent）；" +
				"action=settle 结账（先落 timeline、再清热层，幂等）；" +
				"action=list 只读查看。" +
				"due_at / priority 是事实：超期只回 overdue 标记，不改 stage、不自动升级；" +
				"租约过期不会删任务：下一次 pull 先 reap，回队列并 attempt+1；超过 max_attempt 才进 blocked。" +
				"intent=interrupt 只是随任务带过去的**请求**，是否打断当前回合由 agent 自己决定。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":      map[string]any{"type": "string", "description": "enqueue / pull / ack / handoff / submit / verify / escalate / list / settle"},
					"id":          map[string]any{"type": "string", "description": "任务 id（enqueue 可选；ack / settle 必填）"},
					"to":          map[string]any{"type": "string", "description": "下一手：enqueue / handoff 的业务 agent；escalate 可以是成员"},
					"who":         map[string]any{"type": "string", "description": "动作发起人：pull / ack / handoff / submit / escalate 的业务 agent；verify 是验收人"},
					"title":       map[string]any{"type": "string", "description": "一句话任务（enqueue）"},
					"note":        map[string]any{"type": "string", "description": "正文 / 回执说明"},
					"domain":      map[string]any{"type": "string", "description": "业务域 slug（可选）"},
					"project":     map[string]any{"type": "string", "description": "项目 slug（可选）"},
					"session":     map[string]any{"type": "string", "description": "会话 id（可选；不填 = 沿用 agent 当前会话）"},
					"intent":      map[string]any{"type": "string", "description": "queue / interrupt / new_session（默认 queue；ANC 只转达）"},
					"status":      map[string]any{"type": "string", "description": "ack / settle 的状态词：done / blocked / failed / cancelled …（认不出的照收）"},
					"fence":       map[string]any{"type": "number", "description": "pull 返回的围栏号；ack 可选，handoff / submit 必填，running 中 escalate 必填"},
					"max_attempt": map[string]any{"type": "number", "description": "enqueue 可选：失联几次后不再自动回队列（默认 3）"},
					"max_hop":     map[string]any{"type": "number", "description": "enqueue 可选：最多交接几次（默认 6）"},
					"root":        map[string]any{"type": "string", "description": "enqueue 可选：根 case id（默认 = 任务 id）"},
					"parent":      map[string]any{"type": "string", "description": "enqueue 可选：父工作项 id"},
					"accept":      map[string]any{"type": "string", "description": "验收口径（enqueue 可选，submit 可用已有值）"},
					"due_at":      map[string]any{"type": "string", "description": "截止时刻（RFC3339；enqueue 可选；空 = 没定截止）"},
					"priority":    map[string]any{"type": "string", "description": "优先级（自由文本；enqueue 可选；热层不猜大小）"},
					"reviewer":    map[string]any{"type": "string", "description": "submit：验收人（业务 agent 或成员）"},
					"verdict":     map[string]any{"type": "string", "description": "verify：accepted / rejected"},
					"limit":       map[string]any{"type": "number", "description": "pull / list 最多几条（默认 pull=1、list=50）"},
					"kind":        map[string]any{"type": "string", "description": "settle 落库类型：execution / decision / note（默认 execution）"},
					"refs":        map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "引用 / 证据（enqueue / handoff / submit / settle 可选）"},
				},
				"required": []string{"action"},
			},
			Call: g.taskOp,
		}, {
			Name: "anc_session",
			Description: "会话归属（**只记录，不控制 harness**）：get 看当前会话与名下任务；" +
				"rotate 换一个新的会话 id（等价于 ANC 侧记下 /new，之后的任务默认落到新会话）。" +
				"它不会杀进程、不会打断正在跑的回合 —— 真正的会话切换由 agent 自己执行。",
			InputSchema: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"action":     map[string]any{"type": "string", "description": "get / rotate"},
					"who":        map[string]any{"type": "string", "description": "业务 agent（slug 或 name）"},
					"session_id": map[string]any{"type": "string", "description": "rotate 可选：指定新会话 id；不填则生成"},
				},
				"required": []string{"action", "who"},
			},
			Call: g.sessionOp,
		}},
		Log: func(format string, a ...any) { fmt.Printf("  · "+format+"\n", a...) },
	}
}

// agentHeartbeat 收一次业务 agent 的心跳。
//
// 身份先过 agents.md：只有**已登记**的业务 agent 才能报心跳。理由很直接 ——
// 看板上的「在线」若允许自报，任何人都能把一个查无此人的名字点亮；那一条绿灯就是假的。
func (g *envelopeIngress) agentHeartbeat(args map[string]any) (string, bool) {
	who := strings.TrimSpace(strArg(args, "who"))
	if who == "" {
		return "心跳需要 who（agents.md 里的 slug 或 name）", true
	}
	if g.Agents == nil {
		return "热层没接上 —— 心跳无处可写（起接入面时给 --hot-addr 或设 ANC_HOT_ADDR）", true
	}
	o, err := org.Load(g.Vault)
	if err != nil {
		return "真相源加载失败，认不出这个 agent：" + err.Error() + "\n（先修 org：anc org check <vault>）", true
	}
	a, why := findAgent(o, who)
	if why != "" {
		return why, true
	}
	h, err := g.Agents.BeatAgent(hot.AgentHeartbeat{
		Slug:    a.Slug,
		Status:  strings.TrimSpace(strArg(args, "status")),
		TaskID:  strings.TrimSpace(strArg(args, "task_id")),
		Note:    strings.TrimSpace(strArg(args, "note")),
		Session: strings.TrimSpace(strArg(args, "session")),
	})
	if err != nil {
		return "心跳没记上：" + err.Error(), true
	}
	return mustJSON(map[string]any{
		"ok":               true,
		"slug":             h.Slug,
		"name":             a.Name,
		"domain":           a.Domain,
		"role":             a.Role,
		"status":           h.Status,
		"task_id":          h.TaskID,
		"note":             h.Note,
		"as_of":            h.AsOf,
		"stale_after_secs": int64(g.Agents.AgentStale() / time.Second),
	}), false
}

// taskOp 是任务队列的唯一入口：enqueue / pull / ack / list。
// 它**不**调用任何「给 agent 发消息 / 杀会话」的能力 —— 队列是 ANC 与 agent 之间
// 唯一的下发路径，agent 自己 pull，才知道自己有没有空接。
func (g *envelopeIngress) taskOp(args map[string]any) (string, bool) {
	if g.Tasks == nil {
		return "热层没接上 —— 任务队列无处可写（起接入面时给 --hot-addr 或设 ANC_HOT_ADDR）", true
	}
	action := strings.ToLower(strings.TrimSpace(strArg(args, "action")))
	o, err := org.Load(g.Vault)
	if err != nil {
		return "真相源加载失败，认不出 agent：" + err.Error(), true
	}
	switch action {
	case "enqueue":
		to, why := findAgent(o, strArg(args, "to"))
		if why != "" {
			return why, true
		}
		id := strings.TrimSpace(strArg(args, "id"))
		if id == "" {
			id = fmt.Sprintf("t-%d", g.now().UnixNano())
		}
		// 先看「这个人手上还有什么」—— 回话里把冲突摊开，让人 / agent 自己决定排队还是请求打断。
		active := []hot.State{}
		if list, lerr := g.Tasks.List(); lerr == nil {
			for _, t := range list {
				if t.To == to.Slug && (t.Status == "queued" || t.Status == "running") {
					active = append(active, t)
				}
			}
		}
		intent := strings.ToLower(strings.TrimSpace(strArg(args, "intent")))
		if intent == "" {
			intent = "queue"
		}
		session := strings.TrimSpace(strArg(args, "session"))
		if session == "" && g.Agents != nil {
			// 入队时就把「哪条会话」钉住：之后 rotate 只影响新任务，
			// 不把已经排队的活悄悄挪到另一条会话里。
			if h, ok, herr := g.Agents.GetAgent(to.Slug); herr == nil && ok {
				session = h.Session
			}
		}
		saved, err := g.Tasks.EnqueueTask(hot.TaskSpec{
			ID: id, To: to.Slug, By: firstNonEmpty(strArg(args, "by"), "anc"),
			Title: strArg(args, "title"), Note: strArg(args, "note"),
			Domain: strArg(args, "domain"), Project: strArg(args, "project"),
			Session: session, Intent: intent,
			Root: strArg(args, "root"), Parent: strArg(args, "parent"),
			Accept: strArg(args, "accept"), DueAt: strArg(args, "due_at"), Priority: strArg(args, "priority"),
			Refs:       listArg(args, "refs"),
			MaxAttempt: intArg(args, "max_attempt", 0), MaxHop: intArg(args, "max_hop", 0),
		})
		if err != nil {
			return "任务没入队：" + err.Error(), true
		}
		running := 0
		for _, t := range active {
			if t.Status == "running" {
				running++
			}
		}
		return mustJSON(map[string]any{
			"ok": true, "task": taskMap(saved, ""),
			"active": activeTasks(active), "active_running": running,
			"queue_behind_running": running > 0 && intent != "interrupt",
			"interrupt_requested":  intent == "interrupt",
			"note": "已入队。ANC 不会主动插话；agent 下次 pull 才会看到。" +
				"intent=interrupt 只是请求，是否打断当前回合由 agent 自己决定。",
		}), false
	case "pull":
		who, why := findAgent(o, strArg(args, "who"))
		if why != "" {
			return why, true
		}
		current := ""
		if g.Agents != nil {
			if h, ok, herr := g.Agents.GetAgent(who.Slug); herr == nil && ok {
				current = h.Session
			}
		}
		tasks, err := g.Tasks.PullTasks(who.Slug, intArg(args, "limit", 1), g.taskLease(), current)
		if err != nil {
			return "任务拉不了：" + err.Error(), true
		}
		out := make([]map[string]any, 0, len(tasks))
		for _, t := range tasks {
			out = append(out, taskMap(t, current))
		}
		note := "没有交给你、还没被拉走的任务"
		if len(out) > 0 {
			note = "已原子认领。除非任务的 intent=new_session，否则继续用同一会话；" +
				"intent=interrupt 表示 ANC 请求你判断是否打断当前回合 —— 决定权在你。"
		}
		return mustJSON(map[string]any{
			"ok": true, "who": who.Slug, "current_session": current,
			"count": len(out), "tasks": out, "note": note,
		}), false
	case "ack":
		who, why := findAgent(o, strArg(args, "who"))
		if why != "" {
			return why, true
		}
		fence := int64(intArg(args, "fence", 0))
		var saved hot.State
		var err error
		if fence != 0 {
			if f, ok := g.Tasks.(interface {
				AckTaskFenced(string, string, int64, string, string) (hot.State, error)
			}); ok {
				saved, err = f.AckTaskFenced(strArg(args, "id"), who.Slug, fence, strArg(args, "status"), strArg(args, "note"))
			} else {
				saved, err = g.Tasks.AckTask(strArg(args, "id"), who.Slug, strArg(args, "status"), strArg(args, "note"))
			}
		} else {
			saved, err = g.Tasks.AckTask(strArg(args, "id"), who.Slug, strArg(args, "status"), strArg(args, "note"))
		}
		if err != nil {
			return "回执没记上：" + err.Error(), true
		}
		return mustJSON(map[string]any{"ok": true, "task": taskMap(saved, "")}), false
	case "handoff":
		from, why := findAgent(o, strArg(args, "who"))
		if why != "" {
			return why, true
		}
		target, why := findAgent(o, strArg(args, "to"))
		if why != "" {
			return why, true
		}
		id := strings.TrimSpace(strArg(args, "id"))
		note := strings.TrimSpace(strArg(args, "note"))
		if id == "" || note == "" {
			return "handoff 需要 id 与 note（为什么交给下一手）", true
		}
		cross := taskCrossDomain(taskActor{ID: from.Slug, Domain: from.Domain, IsAgent: true},
			taskActor{ID: target.Slug, Domain: target.Domain, IsAgent: true})
		saved, err := g.Tasks.HandoffTask(id, from.Slug, int64(intArg(args, "fence", 0)), target.Slug,
			note, listArg(args, "refs"), cross)
		if err != nil {
			return "交接没成：" + err.Error(), true
		}
		taskAudit(g.Vault, from.Slug, "anc_task_handoff", "task:"+id, audit.ResultOK,
			fmt.Sprintf("to=%s hop=%d cross_domain=%t note=%s", target.Slug, saved.Hop, cross, note))
		return mustJSON(map[string]any{"ok": true, "task": taskMap(saved, ""), "cross_domain": cross}), false
	case "submit":
		author, why := findAgent(o, strArg(args, "who"))
		if why != "" {
			return why, true
		}
		checker, why := resolveTaskActor(o, strArg(args, "reviewer"))
		if why != "" {
			return why, true
		}
		id := strings.TrimSpace(strArg(args, "id"))
		if id == "" {
			return "submit 需要 id", true
		}
		saved, err := g.Tasks.SubmitTask(id, author.Slug, int64(intArg(args, "fence", 0)), checker.ID,
			strArg(args, "accept"), strArg(args, "note"), listArg(args, "refs"))
		if err != nil {
			return "提交没成：" + err.Error(), true
		}
		warn := ""
		if saved.Review.Self {
			warn = "验收人就是提交人 —— 已放行并标记 self，请在看板 / 审计里重点看"
		}
		return mustJSON(map[string]any{"ok": true, "task": taskMap(saved, ""), "warning": warn}), false
	case "verify":
		checker, why := resolveTaskActor(o, strArg(args, "who"))
		if why != "" {
			return why, true
		}
		id := strings.TrimSpace(strArg(args, "id"))
		if id == "" {
			return "verify 需要 id", true
		}
		saved, err := g.Tasks.VerifyTask(id, checker.ID, strArg(args, "verdict"), strArg(args, "note"))
		if err != nil {
			return "验收没成：" + err.Error(), true
		}
		warn := ""
		if saved.Review.Self {
			warn = "验收人就是提交人 —— 已放行并标记 self，不代表独立复核"
		}
		return mustJSON(map[string]any{"ok": true, "task": taskMap(saved, ""), "warning": warn}), false
	case "escalate":
		from, why := resolveTaskActor(o, strArg(args, "who"))
		if why != "" {
			return why, true
		}
		target, why := resolveTaskActor(o, strArg(args, "to"))
		if why != "" {
			return why, true
		}
		id := strings.TrimSpace(strArg(args, "id"))
		note := strings.TrimSpace(strArg(args, "note"))
		if id == "" || note == "" {
			return "escalate 需要 id 与 note（卡在哪）", true
		}
		cross := taskCrossDomain(from, target)
		saved, err := g.Tasks.EscalateTask(id, from.ID, int64(intArg(args, "fence", 0)), target.ID, note)
		if err != nil {
			return "升级没成：" + err.Error(), true
		}
		taskAudit(g.Vault, from.ID, "anc_task_escalate", "task:"+id, audit.ResultOK,
			fmt.Sprintf("to=%s cross_domain=%t note=%s", target.ID, cross, note))
		return mustJSON(map[string]any{"ok": true, "task": taskMap(saved, ""), "cross_domain": cross}), false
	case "settle":
		id := strings.TrimSpace(strArg(args, "id"))
		if id == "" {
			return "settle 需要 id", true
		}
		by := ""
		if w := strings.TrimSpace(strArg(args, "who")); w != "" {
			a, why := findAgent(o, w)
			if why != "" {
				return why, true
			}
			by = a.Slug
		}
		res, err := tasksettle.Settle(g.Tasks, g.Vault, id, tasksettle.Opts{
			By: by, Title: strArg(args, "title"), Status: strArg(args, "status"),
			Kind: strArg(args, "kind"), Note: strArg(args, "note"), Refs: listArg(args, "refs"),
		})
		if err != nil {
			return "结账没成：" + err.Error(), true
		}
		note := "已先落 timeline、再清热层。"
		if res.Already {
			note = "这条早已沉淀，本次没重复写。"
		}
		out := map[string]any{
			"ok": true, "already": res.Already, "entry": res.Entry, "note": note,
		}
		if res.Path != "" {
			out["timeline"] = res.Path
		}
		if res.Task.ID != "" {
			out["task"] = taskMap(res.Task, "")
		}
		return mustJSON(out), false
	case "list":
		list, err := g.Tasks.List()
		if err != nil {
			return "任务读不了：" + err.Error(), true
		}
		who := strings.TrimSpace(strArg(args, "who"))
		if who != "" {
			a, why := findAgent(o, who)
			if why != "" {
				return why, true
			}
			who = a.Slug
		}
		to := strings.TrimSpace(strArg(args, "to"))
		if to != "" {
			a, why := findAgent(o, to)
			if why != "" {
				return why, true
			}
			to = a.Slug
		}
		status := strings.TrimSpace(strArg(args, "status"))
		limit := intArg(args, "limit", 50)
		if limit > 200 {
			limit = 200
		}
		out := make([]map[string]any, 0, limit)
		for _, t := range list {
			if len(out) >= limit {
				break
			}
			if who != "" && t.To != who && t.By != who {
				continue
			}
			if to != "" && t.To != to {
				continue
			}
			if status != "" && t.Status != status {
				continue
			}
			out = append(out, taskMap(t, ""))
		}
		return mustJSON(map[string]any{"ok": true, "count": len(out), "tasks": out}), false
	}
	return "不认识的 action：" + action + "（enqueue / pull / ack / handoff / submit / verify / escalate / list / settle）", true
}

// sessionOp 只记录会话归属，不控制 harness。
func (g *envelopeIngress) sessionOp(args map[string]any) (string, bool) {
	if g.Agents == nil {
		return "热层没接上 —— 会话归属无处可写（起接入面时给 --hot-addr 或设 ANC_HOT_ADDR）", true
	}
	action := strings.ToLower(strings.TrimSpace(strArg(args, "action")))
	o, err := org.Load(g.Vault)
	if err != nil {
		return "真相源加载失败，认不出 agent：" + err.Error(), true
	}
	a, why := findAgent(o, strArg(args, "who"))
	if why != "" {
		return why, true
	}
	h, _, err := g.Agents.GetAgent(a.Slug)
	if err != nil {
		return "会话读不了：" + err.Error(), true
	}
	switch action {
	case "get":
		tasks := []hot.State{}
		if g.Tasks != nil {
			if list, lerr := g.Tasks.List(); lerr == nil {
				for _, t := range list {
					if t.To == a.Slug && (t.Status == "queued" || t.Status == "running") {
						tasks = append(tasks, t)
					}
				}
			}
		}
		return mustJSON(map[string]any{
			"ok": true, "slug": a.Slug, "name": a.Name, "session": h.Session,
			"as_of": h.AsOf, "status": h.Status, "tasks": activeTasks(tasks),
			"note": "会话 id 只是 ANC 侧的归属记录；它不代表 harness 的真实 session。",
		}), false
	case "rotate":
		id := strings.TrimSpace(strArg(args, "session_id"))
		if id == "" {
			id = fmt.Sprintf("s-%d", g.now().UnixNano())
		}
		h.Slug = a.Slug
		h.Session = id
		h.AsOf = g.now().Format(time.RFC3339)
		saved, err := g.Agents.BeatAgent(h)
		if err != nil {
			return "新会话没记上：" + err.Error(), true
		}
		return mustJSON(map[string]any{
			"ok": true, "slug": a.Slug, "session": saved.Session, "as_of": saved.AsOf,
			"note": "只换了归属。没有杀进程、没有打断任何回合；agent 自己决定何时 /new。",
		}), false
	}
	return "不认识的 action：" + action + "（get / rotate）", true
}

func (g *envelopeIngress) taskLease() time.Duration {
	if g.TaskLease > 0 {
		return g.TaskLease
	}
	return hot.DefaultTaskLease
}

func taskMap(s hot.State, currentSession string) map[string]any {
	session := s.Session
	if strings.TrimSpace(session) == "" {
		session = currentSession
	}
	now := time.Now()
	overdue := s.Overdue(now)
	var overdueSecs int64
	if d, ok := s.OverdueFor(now); ok {
		overdueSecs = int64(d / time.Second)
	}
	refs := s.Refs
	if refs == nil {
		refs = []string{}
	}
	return map[string]any{
		"id": s.ID, "status": s.Status, "stage": s.Stage,
		"fence": s.Fence, "attempt": s.Attempt, "max_attempt": s.MaxAttempt,
		"lease_to": s.LeaseTo, "lease_no_expiry": s.LeaseNoExpiry,
		"title": s.Title, "note": s.Note,
		"by": s.By, "from": s.From, "to": s.To, "domain": s.Domain, "project": s.Project,
		"root": s.Root, "parent": s.Parent, "accept": s.Accept,
		"due_at": s.DueAt, "priority": s.Priority, "overdue": overdue, "overdue_secs": overdueSecs,
		"hop": s.Hop, "max_hop": s.MaxHop, "refs": refs,
		"handoff": s.Handoff, "review": s.Review,
		"session": session, "intent": s.Intent, "version": s.Version,
		"same_session": currentSession == "" || session == currentSession,
		"as_of":        s.AsOf,
	}
}

func activeTasks(list []hot.State) []map[string]any {
	out := make([]map[string]any, 0, len(list))
	for _, t := range list {
		out = append(out, taskMap(t, ""))
	}
	return out
}

// findAgent 把调用方写的身份解成一个已登记的业务 agent。
// 先认 slug，再认 name；都认不出就回一句「有哪些」—— 不让它去猜。
func findAgent(o *org.Org, who string) (org.Agent, string) {
	for _, a := range o.Agents {
		if a.Slug == who {
			return a, ""
		}
	}
	for _, a := range o.Agents {
		if a.Name == who {
			return a, ""
		}
	}
	for _, a := range o.Agents {
		if strings.EqualFold(a.Slug, who) || strings.EqualFold(a.Name, who) {
			return a, ""
		}
	}
	slugs := make([]string, 0, len(o.Agents))
	for _, a := range o.Agents {
		slugs = append(slugs, a.Slug)
	}
	if len(slugs) == 0 {
		return org.Agent{}, "agents.md 里没有业务 agent —— 这个身份查无此人"
	}
	return org.Agent{}, fmt.Sprintf("agents.md 里没有 %q —— 身份不许自报。现有：%s", who, strings.Join(slugs, "、"))
}

// sendEnvelope 收一封信：拼信封 → Parse → Bind → 落盘 → 回六问六答。
func (g *envelopeIngress) sendEnvelope(args map[string]any) (string, bool) {
	now := g.now()
	id := strArg(args, "id")
	if id == "" {
		// 服务端补 id 与 ts：harness 不该为「这封信叫什么」操心。
		id = fmt.Sprintf("e-%d", now.UnixNano())
	}
	wire := map[string]any{"id": id, "ts": now.Format(time.RFC3339)}
	for _, k := range []string{"who", "on_behalf_of", "kind", "body"} {
		if v := strArg(args, k); v != "" {
			wire[k] = v
		}
	}
	scope := map[string]any{}
	if v := strArg(args, "scope_domain"); v != "" {
		scope["domain"] = v
	}
	if v := strArg(args, "scope_project"); v != "" {
		scope["project"] = v
	}
	if len(scope) > 0 {
		wire["scope"] = scope
	}
	if v := listArg(args, "refs"); len(v) > 0 {
		wire["refs"] = v
	}
	if v := listArg(args, "needs"); len(v) > 0 {
		wire["needs"] = v
	}
	raw, err := json.Marshal(wire)
	if err != nil {
		return "拼信封失败：" + err.Error(), true
	}
	e, err := envelope.Parse(raw)
	if err != nil {
		return "这封信读不懂，没收：" + err.Error(), true
	}
	o, err := org.Load(g.Vault)
	if err != nil {
		return "真相源加载失败，绑不了：" + err.Error() + "\n（先修 org：anc org check <vault>）", true
	}
	issues := envelope.Bind(o, e, o.Policy)
	// 授权那一组：主体（on_behalf_of 优先）＋客体（scope.domain）有没有 grant 覆盖。
	// verdict 不是装饰 —— 「行使必留痕」要有痕可留（下面两个审计落点全靠它）。
	gated, verdict := envelope.Gate(o, e, o.Policy)
	issues = append(issues, gated...)
	fatal, warn := splitIssues(issues)

	var b strings.Builder
	if len(fatal) > 0 {
		// fatal 在这个库里的定义就是「阻止落盘」（org/rules.go）—— 所以拒收：不写信封日志。
		// **但拒也要留一条痕**（SPEC §6 不变量 4「行使必留痕」，含被拒的那一次）：
		// 被拒的信封进不了信封日志，所以那一条痕必须落在这儿 —— 否则「谁想递什么、
		// 为什么被拒」一个字都不剩，而「想行使但没被授权」恰恰是审计最该答的那一问。
		fmt.Fprintf(&b, "拒收（%d 项红档；信封日志没写）：\n", len(fatal))
		for _, i := range fatal {
			fmt.Fprintf(&b, "  🔴 [%s] %s\n", i.Rule, i.Msg)
		}
		if aerr := g.auditEnvelope(verdict, e.ID, audit.ResultDenied, denyWhy(fatal), now); aerr != nil {
			fmt.Fprintf(&b, "（并且这次拒收没进审计：%v）\n", aerr)
		}
		return b.String(), true
	}
	// A5：收件与入账是两段，各自的成功边界不同 —— **先有收件，再有入账**。
	//
	// 反过来（先写“准入 ok”、后写信封）会造出一笔看起来像收件的账：
	// 落盘失败时客户端听说“不算数”，审计里却躺着一条 ok。
	rec := envelope.Record{Envelope: e, At: now.Format(time.RFC3339), Findings: envelope.ToFindings(issues)}
	path, err := envelope.Append(g.DataDir, rec)
	if err != nil {
		// 没落盘 = 没收件。跨域那一次「想行使」仍要留痕吗？
		// 不留：此刻既没收件、也没获得业务权，写 ok 会假；写 denied 会假（准入是允许的）。
		// 如实说“未收件”即可 —— 这一笔在账上就是“没有发生”。
		return "没收到（准入通过，但收件落不了盘）：" + err.Error() + "\n（修好后重发 —— 重发会按那时的权限重判）", true
	}
	// 跨域且进了门 = 一次真行使 → 留一条 ok 的痕。域内信封不通 grant，也就不进 audit
	// （它不是一次「跨域 / 跨通道」行使，信封日志已经记着它）。
	auditGap := ""
	if verdict.CrossDomain {
		if aerr := g.auditEnvelope(verdict, e.ID, audit.ResultOK, gateNote(verdict), now); aerr != nil {
			auditGap = aerr.Error()
		}
	}
	fmt.Fprintf(&b, "收了，已落 %s\n", path)
	if auditGap != "" {
		fmt.Fprintf(&b, "⚠️  这一笔还没进审计（收件已成功，审计待补）：%s\n", auditGap)
	}
	b.WriteString("\n")
	for _, l := range e.Brief() {
		fmt.Fprintf(&b, "  %s：%s\n", l.Q, l.A)
	}
	if len(warn) == 0 {
		b.WriteString("\n绑定：0 项发现。")
		return b.String(), false
	}
	fmt.Fprintf(&b, "\n绑定：%d 项非红档发现（照收，只是记下来）：\n", len(warn))
	for _, i := range warn {
		fmt.Fprintf(&b, "  🟡 [%s] %s\n", i.Rule, i.Msg)
	}
	return b.String(), false
}

func strArg(args map[string]any, k string) string {
	if v, ok := args[k].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

// intArg 收 MCP 的数值参数：JSON 解出来是 float64；也顺手认字符串。
// 读不懂或 <= 0 时回默认值 —— 不把「0 条」当成用户明确要的 0，那样会静默什么都不做。
func intArg(args map[string]any, k string, def int) int {
	switch v := args[k].(type) {
	case float64:
		if int(v) > 0 {
			return int(v)
		}
	case int:
		if v > 0 {
			return v
		}
	case string:
		if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil && n > 0 {
			return n
		}
	}
	return def
}

func listArg(args map[string]any, k string) []string {
	raw, ok := args[k].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, v := range raw {
		if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

// auditEnvelope 给一次**跨域**入站行使留一条痕（SPEC §6 不变量 4）。
//
// 什么时候记：只有跨域才记。域内信封不通 grant，也就不是一次「跨域 / 跨通道」行使。
//
// 结果怎么填（这里有一条**如实记**的边界）：
//   - 跨域 + 命中一条 grant → ok，`Detail` 写明是哪一条；
//   - 跨域 + 没有覆盖 + 拒收  → denied（想行使，权没给）；
//   - 跨域 + 没有覆盖 + 规则是 warn 档照收 → **ok**，`Why` 写明「照收」。
//     它确实进来了，写成 denied 是假话；audit 的四档（ok/denied/failed/unknown）答不了
//     「照收但未授权」这一档，所以那件事由**信封日志的 findings** 记着（两条腿互补）。
//
// **类别先记 invoke**：信封的 action 这一维**还没定**（信封里就没有这个字段，见 gate.go 注释）——
// 这里记的是「行使了**接入面这一个调用**」，不是「这封信的业务动作」。等 kind → action 那张表
// 拍出来，改的就是这一行（届时它应该变成数据）。
func (g *envelopeIngress) auditEnvelope(v envelope.GateOutcome, envelopeID, result, why string, at time.Time) error {
	actor := v.Subject
	if actor == "" {
		actor = "unknown"
	}
	object := v.Domain
	if object != "" {
		object = "domain:" + object
	}
	rec := audit.Record{
		ID:         fmt.Sprintf("send-%d-%s", at.UnixNano(), audit.ShardName(actor)),
		At:         at.Format(time.RFC3339),
		Actor:      actor,
		Role:       roleOrSystem(g.Vault, actor),
		Action:     audit.ActionInvoke,
		Object:     object,
		Result:     result,
		Why:        clipRunes(why, 200),
		OnBehalfOf: v.OnBehalfOf,
		Tool:       "anc_send_envelope",
		Source:     "serve",
		Detail:     grantDetail(v),
		// Ref 是「这笔账对应哪一份收件」的唯一线索 —— 补账恢复靠它判"入过账没有"。
		Ref: "envelope:" + strings.TrimSpace(envelopeID),
	}
	if _, err := audit.Append(g.Vault, rec); err != nil {
		fmt.Fprintf(os.Stderr, "⚠️  入站信封没留上痕（audit）：%v\n", err)
		return err
	}
	return nil
}

// denyWhy 把拒收的理由折成一句（取第一条红档的原文）—— 审计要的是当时那句话，不是转述。
func denyWhy(fatal []org.Issue) string {
	if len(fatal) == 0 {
		return ""
	}
	return fatal[0].Rule + "：" + fatal[0].Msg
}

// gateNote 是「进了门」时的补充说明：命中 grant 就不写；靠 warn 档进来的要写明。
func gateNote(v envelope.GateOutcome) string {
	if v.Requesting {
		return "提案：请求授权 —— 不判授权（提案不是行使；否则还没拿到权的人永远提不出请求）"
	}
	if v.Grant == "" {
		return "跨域未见 grant 覆盖：grant.match.missing 是 warn 档，照收（这条发现记在信封日志里）"
	}
	return ""
}

func grantDetail(v envelope.GateOutcome) string {
	if v.Grant == "" {
		return ""
	}
	return "grant " + v.Grant
}

// clipRunes 按 rune 截断（不是按字节）—— 按字节切会把一个汉字劈成两半，落盘就是坏码。
func clipRunes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}

func cmdEnvelopeServe(args []string) int {
	fs := flag.NewFlagSet("envelope serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8791", "监听地址")
	insecureBind := fs.Bool("insecure-bind", false, "允许绑到非回环地址（默认拒绝；要给别人用请走 ssh 端口转发）")
	data := fs.String("data", "", "运行态 data 目录（信封日志落这儿）")
	hotAddr := fs.String("hot-addr", "", "热层地址（读出口的「派给我的待办」用它；默认 "+hot.DefaultAddr+"；也可用 ANC_HOT_ADDR）")
	hotPrefix := fs.String("hot-prefix", "", "热层 key 前缀（默认 "+hot.DefaultPrefix+"；也可用 ANC_HOT_PREFIX）")
	agentStale := fs.Duration("agent-stale", 0, "多久没心跳不算在线（默认 "+hot.DefaultAgentStale.String()+"；也可用 ANC_AGENT_STALE）")
	taskLease := fs.Duration("task-lease", 0, "pull 之后的认领租约（默认 "+hot.DefaultTaskLease.String()+"；也可用 ANC_TASK_LEASE）")
	flagArgs, posArgs := splitArgs(args, map[string]bool{"insecure-bind": true})
	if err := fs.Parse(flagArgs); err != nil {
		return 2
	}
	if len(posArgs) != 1 {
		fmt.Fprint(os.Stderr, envelopeServeUsage)
		return 2
	}
	vault, err := filepath.Abs(posArgs[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 2
	}
	if st, err := os.Stat(vault); err != nil || !st.IsDir() {
		fmt.Fprintf(os.Stderr, "错误：vault 目录不存在或不是目录：%s\n", vault)
		return 1
	}
	dataDir := *data
	if dataDir == "" {
		dataDir = filepath.Join(filepath.Dir(vault), "data")
	} else if a, err := filepath.Abs(dataDir); err == nil {
		dataDir = a
	}
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		fmt.Fprintf(os.Stderr, "错误：建不了 data 目录：%v\n", err)
		return 1
	}

	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "错误：监听 %s 失败：%v\n", *addr, err)
		return 1
	}
	// 3000 并发同时连进来时，默认 accept 队列会溢出（内核回 RST，客户端看到 refused）。
	raiseBacklog(ln, 4096)
	if ok, why := checkBindAddr(ln.Addr(), *insecureBind); !ok {
		_ = ln.Close()
		fmt.Fprintf(os.Stderr, "错误：%s\n", why)
		return 1
	} else if why != "" {
		fmt.Fprintf(os.Stderr, "⚠️  %s\n", why)
	}
	defer func() { _ = ln.Close() }()

	urlHost := ln.Addr().String()
	if tcp, ok := ln.Addr().(*net.TCPAddr); ok {
		if tcp.IP.IsUnspecified() {
			urlHost = net.JoinHostPort("127.0.0.1", strconv.Itoa(tcp.Port))
		}
	}

	// 起之前先看一眼真相源：红的照样起（接入面正是用来看「哪里坏了」的），但要说出来。
	if o, err := org.Load(vault); err == nil {
		printIssues(o.Warnings)
	} else {
		fmt.Fprintf(os.Stderr, "⚠️  真相源现在有红档发现（绑定会带上它们）：\n%v\n", err)
	}

	// 热层：「派给我的待办」从这儿来。接不上**不拦接入面** —— 递信封、要上下文照样能用，
	// 读出口会把「这一段答不了」如实写进 gaps（同 board serve 那条口径）。
	// 只在接上了才往接口里塞：`var st *hot.Store` 直接塞进去会变成一个
	// 「非 nil 的接口、里面是个 nil 指针」—— `g.Hot == nil` 于是判不出来，
	// 读出口会走进 (*hot.Store)(nil).List() 当场 panic。没接上就让它一直是 nil。
	var hotStore *hot.Store
	hotAddrShown := firstNonEmpty(*hotAddr, os.Getenv("ANC_HOT_ADDR"), hot.DefaultAddr)
	if st, err := hot.Open(hot.Config{
		Addr:       hotAddrShown,
		Prefix:     firstNonEmpty(*hotPrefix, os.Getenv("ANC_HOT_PREFIX")),
		AgentStale: firstDuration(*agentStale, envDuration("ANC_AGENT_STALE")),
	}); err != nil {
		fmt.Fprintf(os.Stderr, "注意：热层没接上（%v）—— 读出口里「派给我的待办」那一段会如实报缺。\n", err)
	} else {
		defer st.Close()
		hotStore = st
	}

	g := &envelopeIngress{
		Vault: vault, DataDir: dataDir, Now: time.Now,
		TaskLease: firstDuration(*taskLease, envDuration("ANC_TASK_LEASE")),
	}
	if hotStore != nil {
		// 同一个底层对象、两条视角：任务（读出口）与心跳（agent 在线态）。
		// 只在接上时才塞接口 —— 否则会变成「非 nil 的接口里装着 nil 指针」（见上面那段注释）。
		g.Hot = hotStore
		g.Agents = hotStore
		g.Tasks = hotStore
	}
	// 起服务时先补一次账（A5-3）：上次「收件成功、入账失败」的那几笔，在这里补齐。
	// 补不动就喊一声，**不带病起服务**的假象：账缺一条是事实，得让人看见。
	if n, rerr := g.recoverEnvelopeAudit(); rerr != nil {
		fmt.Fprintf(os.Stderr, "注意：补账没跑成（%v）—— 上次「收了但没入账」的那几笔仍然是缺的\n", rerr)
	} else if n > 0 {
		fmt.Fprintf(os.Stderr, "补账：%d 笔已收件、未入账的跨域信封补上了审计\n", n)
	}

	fmt.Printf("ANC 接入面已起（MCP · streamable HTTP · 无状态）：\n")
	fmt.Printf("  地址   http://%s/mcp\n", urlHost)
	fmt.Printf("  vault  %s\n", vault)
	fmt.Printf("  日志   %s\n", filepath.Join(dataDir, envelope.DirName))
	fmt.Printf("  工具   anc_send_envelope · anc_read_context · anc_agent_heartbeat · anc_task · anc_session\n")
	fmt.Printf("  热层   %s（「派给我的待办」走它；没接上就如实报缺，不编）\n", hotAddrShown)
	fmt.Printf("  接入   claude mcp add --transport http anc http://%s/mcp\n", urlHost)
	fmt.Printf("  退出   Ctrl-C\n\n")

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	srv := &http.Server{Handler: g.srv().Handler(), ReadHeaderTimeout: 10 * time.Second}
	errc := make(chan error, 1)
	go func() { errc <- srv.Serve(ln) }()

	select {
	case <-ctx.Done():
		fmt.Println("\n收到中断，正在关闭接入面…")
		shutCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if err := srv.Shutdown(shutCtx); err != nil {
			fmt.Fprintf(os.Stderr, "关闭时出错：%v\n", err)
			return 1
		}
		return 0
	case err := <-errc:
		if errors.Is(err, http.ErrServerClosed) {
			return 0
		}
		fmt.Fprintf(os.Stderr, "错误：%v\n", err)
		return 1
	}
}

// recoverEnvelopeAudit 补账：收件已经落盘的跨域信封，如果审计里没有对应的那条，补上。
//
// 判据是 Ref（`envelope:<id>`），不是"看起来像"：同一秒、同主体、相近文本都不算。
// 幂等：补过一次之后 Ref 就存在了，再跑不再加。返回补了几条。
//
// 只补**跨域**那一类：域内信封按口径不进 audit（信封日志已经记着它），补了就是造假账。
func (g *envelopeIngress) recoverEnvelopeAudit() (int, error) {
	recs, err := envelope.Load(g.DataDir)
	if err != nil {
		return 0, err
	}
	if len(recs) == 0 {
		return 0, nil
	}
	o, err := org.Load(g.Vault)
	if err != nil {
		return 0, fmt.Errorf("真相源加载失败，补不了账：%w", err)
	}
	done := map[string]bool{}
	if doc, aerr := audit.Load(g.Vault); aerr == nil {
		for _, r := range doc.Records {
			if ref := strings.TrimSpace(r.Ref); ref != "" {
				done[ref] = true
			}
		}
	} else {
		return 0, fmt.Errorf("审计读不动，补不了账：%w", aerr)
	}

	fixed := 0
	for _, lr := range recs {
		e := lr.Envelope
		id := strings.TrimSpace(e.ID)
		if id == "" {
			continue // 连身份都没有的记录不猜（旧数据）
		}
		ref := "envelope:" + id
		if done[ref] {
			continue
		}
		_, verdict := envelope.Gate(o, e, o.Policy)
		if !verdict.CrossDomain {
			continue
		}
		at, perr := time.Parse(time.RFC3339, strings.TrimSpace(lr.At))
		if perr != nil {
			at = g.now()
		}
		if err := g.auditEnvelope(verdict, id, audit.ResultOK, gateNote(verdict), at); err != nil {
			return fixed, err
		}
		done[ref] = true
		fixed++
	}
	return fixed, nil
}
