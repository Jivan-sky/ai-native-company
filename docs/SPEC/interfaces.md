# ANC 接口与宿主接入

接一个已经登录的 Agent，先接 `anc envelope serve` 的 MCP。Agent 可以查岗位上下文、领取工作、交付证据。组织管理员通过 `anc` CLI 配置权威源、派单和处理异常。BI 或其他读者可以独立消费 `anc board serve` 的 HTTP 投影。两个服务分别启动，只有需要看板 HTTP 或可选 Python 适配层时才需要启动后者。

## CLI 管理入口

命令行的一级入口由 `main()` 分发。下表列出全部一级命令，部分常用子命令紧随其后。表中的动词属于各自命令，具体参数、输入目录和返回码以对应子命令的用法为准。[入口分发](../../runtime/main.go) · [运行手册](../../runtime/README.md)

| 要做的事 | 一级命令 | 读写与前提 |
|---|---|---|
| 建立客户工作区和组织 | `init`、`org`（`init/check/export/who/access`）、`assets`、`doctor` | 初始化写骨架。组织成员、岗位、业务域和授权由 vault 提供。检查可直接读本地文件。 |
| 将组织配置装到宿主 | `render`、`apply`、`probe`、`notify`、`gateway` | 渲染岗位及工具清单，装载依赖 cc-connect。探测只读，通知和网关中继可产生外部动作。macOS 的托管凭据桥尚未实现。 |
| 让 Agent 发现和办理任务 | `envelope`（`check/serve`）、`context`（`pack/freeze`）、`search`、`agent`（`beat/ls`）、`task`、`approvals`、`hot` | `context pack` 与 MCP 共用同一装配逻辑，`freeze` 写副本。队列、租约、待批和心跳需要 Redis。`task` 另有 CLI 的 `route/reap/notify`，`hot` 是人工操作热层的底层入口。 |
| 记录办理过程与业务结果 | `timeline`、`trail`、`audit`、`blocker`、`breakthrough`、`division`、`gate`、`effect`、`bench` | `trail` 读宿主记录，`audit collect` 写归集结果。卡点和突破有各自的登记入口。判断谁拍板、交付证据检查、效果统计、基准测量各有独立口径。 |
| 沉淀经验及接入材料 | `distill`（`ls/draft/check`）、`experience`、`skill`（`list/check/seen`）、`ingest`、`import` | 草稿、经验状态、正式技能和宿主发现分别记录。提案导入可预演。`skill seen` 会写已阅状态。 |
| 连业务数据与运行作业 | `file`、`db`、`catalog`、`job`、`app` | 查询文件/数据库、维护目录与分类、运行或安装定时作业和脚本应用。查询与维护配置的子命令具有不同副作用。 |
| 模型调用和授权 | `models`、`prices`、`model`、`chat`、`delegate`、`authz` | 模型清册和价格表支持检查。委派票据供模型/数据调用。组织授权另有签发、撤回和生效判定。模型或外部系统由部署者接入。 |
| 可选 HTTP 投影及程序信息 | `board`（`serve`）、`help`、`version` | `--help/-h` 和 `--version/-v` 是顶层别名。 |

## MCP 工作协议

服务地址默认是 `http://127.0.0.1:8791/mcp`。客户端以 JSON-RPC 2.0 发送 HTTP POST，先 `initialize`，再发 `notifications/initialized` 和 `tools/list`。服务端回显客户端申报的协议版本，通知返回 HTTP 202 空体。业务调用走 `tools/call`，既检查 JSON-RPC `error`，也检查 `result.isError`。成功时再读取 `result.content[0].text`。服务端只实现无状态工具请求，GET SSE、DELETE 会话终止不在接口内。[协议实现](../../runtime/internal/mcp/mcp.go) · [工具注册与参数](../../runtime/envelope.go)

| 工具 | 调用者提供 | 结果与副作用 |
|---|---|---|
| `anc_read_context` | `who`，可选 `on_behalf_of`、`domain` | 取视野内的业务、资料、职责、技能和相应待办。拒绝和缺失信息随结果返回，服务端写出站审计。 |
| `anc_search` | `who, q`，可选 `domain, limit` | 检索可见知识，返回片段、相对路径等指针。调用记审计。 |
| `anc_get` | `who, path` | 读取可见正文。超出 64 KiB 标 `truncated`，同时给出 `total_bytes`。调用记审计。 |
| `anc_send_envelope` | `who, body`，可附范围、代谁、证据与需求 | 解析组织引用和跨域授权。成功追加信封，拒收或跨域行使另有审计。普通绑定发现按组织策略定级。 |
| `anc_agent_heartbeat` | `who`，可附 `status, task_id, note, session` | 写业务 Agent 的当前状态。热层按 Agent slug 保留最近一条，两台主机使用同一 slug 会共用该条记录。 |
| `anc_task` | `action`，其余字段按下表 | 查询、认领、回执、交接、验收、结账。相同任务沿用同一个 `id`。 |
| `anc_session` | `action, who`，`rotate` 可附 `session_id` | `get` 读取 ANC 的会话归属与活跃任务，`rotate` 改写归属。启动、恢复和中断原生会话由宿主执行。 |

`anc_task` 直接写热层，`pull` 会认领任务并可回收过期租约。要预览队列请用 `list`。提交产物的应用应保存任务 ID、认领返回的 `fence` 和可复查的产物引用。[任务工具](../../runtime/envelope.go) · [热层任务规则](../../runtime/internal/hot/task.go) · [结账规则](../../runtime/internal/tasksettle)

| action | 调用要点 | 可观察结果 |
|---|---|---|
| `enqueue` | 指定 `to`，建议给稳定的 `id`、`title`、`accept` | 返回任务和接收方已有的活跃工作。宿主下次主动拉取才能收到。 |
| `list` | 可按 `who/to` 等参数筛选 | 返回列表，无认领。 |
| `pull` | `who`，可设 `limit` | 回传领到的任务、`fence`、版本与会话归属。空列表表示本次没有领到。 |
| `ack` | `id, who, status`，接入方应带回 `fence` | 更新执行状态。省略围栏号仍有兼容路径，旧客户端回执不能视为已验证围栏。 |
| `handoff` | `id, who, to, fence, note` | 任务交下一手，保留根任务关系。跨域标记和审计与信封的跨域授权采用不同处理。 |
| `submit` | `id, who, fence, reviewer`，验收口径可沿用任务或通过 `accept` 给出，产物放进 `refs` | 任务进入 review，释放租约。引用的内容是否满足要求由验收者检查。 |
| `verify` | `id, who, verdict`，可写原因 | 指定验收人接受或驳回。接受进 done，驳回回作者队列。 |
| `escalate` | `id, who, fence, to, note` | 标为 blocked 并记录升级对象与原因。 |
| `settle` | `id`，可附 `who, note, refs` | 先写 timeline 后清理热层，重复结账可识别。接口还保留直接结账路径。需要独立验收的业务须核对对应验收记录。 |

**独立启动并探测。** 以下命令从仓库根目录运行，假定开发机已有 Go、curl、jq。示例将运行数据放进本次创建的临时目录，只使用仓库的公开组织样本。第一段在终端 A 运行，按 Ctrl-C 停止。

```bash
cd runtime
demo_data=$(mktemp -d)
go run . envelope serve testdata/orgs/domains --data "$demo_data"
```

在终端 B 查询服务实际登记的工具。预期依次得到服务名 `anc-envelope`、初始化通知的空响应、工具数 `7`。这一步可在 Redis 离线时完成。实际执行 `anc_task` 等热层操作需在服务启动时用 `--hot-addr` 指向可连接的 Redis。

```bash
url=http://127.0.0.1:8791/mcp
curl -fsS "$url" -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"check","version":"1"}}}' \
  | jq -r '.result.serverInfo.name'
curl -fsS "$url" -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","method":"notifications/initialized"}'
curl -fsS "$url" -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/list"}' | jq '.result.tools | length'
```

## 看板 HTTP 与机器读取

`anc board serve` 默认监听 `127.0.0.1:8787`，与 MCP 的地址、身份处理和工具集合独立。下表列出全部动态路由。静态资源由 `/` 提供。普通读路由接 GET/HEAD，写路由接 POST。查询与模型类的外层允许 GET/POST，具体调用仍须满足处理器的请求体和票据要求。[路由注册表](../../runtime/internal/board/inventory.go) · [HTTP 方法分发](../../runtime/internal/board/server.go)

| 场景 | 路由 | 如何消费 |
|---|---|---|
| 组织和运行投影 | `/api/board`、`/api/issues`、`/api/runtime`、`/api/dataflow`、`/api/assets`、`/api/agents`、`/api/hot`、`/api/jobs`、`/api/apps`、`/api/models` | 读组织、运行态与登记清单。`/api/issues` 返回组织检查发现。 |
| 业务、BI 与原始证据 | `/api/context`、`/api/search`、`/api/distill`、`/api/timeline`、`/api/precedents`、`/api/ref`、`/api/metrics`、`/api/audit`、`/api/grants`、`/api/approvals` | 读上下文、决策、指标与可定位的原文。按端点处理 `gaps`、热层连接情况和空结果。 |
| 外部数据的目录与查询 | `/api/datasources`、`/api/catalog`、`/api/files`。`/api/query`、`/api/files/ls`、`/api/files/cat` | 前三项读目录或快照。行查询用 POST 并提交 JSON，文件列出和读取用 GET 并给出 ds 与 path。三项实时查询均需有效查询票据。 |
| 业务写入 | `/api/approvals/decide`、`/api/tasks/settle`、`/api/authz/grant`、`/api/authz/revoke` | 审批、任务结账、组织授权或撤回各自写相应领域状态。通用派单与认领入口在 MCP/CLI。 |
| 作业接入 | `/api/intake/preview`、`/api/intake/apply`、`/api/intake/stop` | 都用 POST。预演仅计算差异，后两项改变作业配置。 |
| 模型与短票 | `/api/chat`、`/api/chat/session` | 用 POST 向前者提交 JSON、消费 SSE，后者可签短期票，依赖密钥和部署配置。 |
| 账号与页面 | `/api/auth/login`、`/api/auth/register`、`/api/auth/logout`。`/api/auth/me`、`/auth/feishu/start`、`/auth/feishu/callback`、`/login`、`/next` | 前三项是 POST。后五项为读类路由，包括页面和 SSO 跳转。SSO 需要部署方配置。 |

**身份与权限。** 看板的 `--enforce-authz` 默认关闭。启用后，部分路由按可信入口给出的 `X-ANC-User` 查成员岗位及 `capabilities.md`。例如审核待批需 `approvals.approve`，结账需 `jobs.execute`。能力表中未为 `/api/authz/grant`、`/api/authz/revoke` 指定专属签发权限。处理器调用组织授权领域函数，部署仍需要可信调用者边界。模型与业务数据调用另用委派票据。MCP 按调用参数中的 `who` 解析名册与业务范围，传输层尚未把它绑定到机器凭据。给第二台机器转发端口只解决连接，机器、岗位与会话归属需要分别验收。[看板能力映射](../../runtime/internal/board/identity.go) · [签发写口](../../runtime/internal/board/authzwrite.go) · [MCP 监听边界](../../runtime/bindcheck.go)

**合同快照。** 仓库保存了 board、approvals、timeline、audit、context、grants、runtime、precedents、metrics、ref 十个响应形状。检查比较真实响应的键和类型。字段意义、指标分母与用户可见范围还需业务验证。已有本地看板时，从仓库根运行以下命令。脚本会列出各端点的比较结果，字段缺失或类型变化会报告破坏性变更。[快照文件](../../runtime/contracts) · [检查脚本与约束](../../runtime/dev/contract-check.mjs)

```bash
ANC_BASE=http://127.0.0.1:8787 node runtime/dev/contract-check.mjs
```

## 可选 Python 适配层

`runtime/extras/agent-sdk` 是独立运行的 FastAPI HTTP 转接服务，依赖 FastAPI、Uvicorn 和 HTTPX。通过 `ANC_BASE` 指向看板，配置 `ANC_TOKEN` 时以 Bearer 向下游转发。它只提供四个业务读口和一个自身健康检查。[运行方式](../../runtime/extras/agent-sdk/README.md) · [实现与参数转换](../../runtime/extras/agent-sdk/app.py)

| GET 入口 | 下游及语义 |
|---|---|
| `/agent/board` | `/api/board` |
| `/agent/approvals` | `/api/approvals`。可选参数 `domain` 转发为 `who`，当前 Go 待批处理器读取全部待批，按域过滤尚未实现。 |
| `/agent/timeline` | `/api/timeline`。`limit` 限在 1–500。 |
| `/agent/context` | `/api/context`。`who` 必传，`domain` 可选。 |
| `/healthz` | 报适配器状态和是否配置令牌。验证下游连通需再调业务读口。 |

## Claude Code、Codex 和 DSH

| 宿主 | 可证明的能力 | 接入和验证边界 |
|---|---|---|
| Claude Code | 已在同一台 Mac 的真实 CLI 通过 MCP 对同一任务执行 `pull → submit`。ANC 也有 Claude 会话记录读取器。 | 使用独立的 MCP 配置连接 ANC。登录、工具许可、任务执行、产物生成属于宿主。 |
| Codex | 同一台 Mac 的真实 CLI 接续执行 `verify → settle`。ANC 有 Codex rollout 读取器。 | 使用本次运行的 MCP 配置。宿主需允许调用相应工具，验收应检查实际交付物。 |
| DeepSeek Harness（DSH） | 已用本机原生压缩记录验证 `anc trail`，抽样 18 轮、180 个工具调用与宿主事件一致。 | 读取器借助宿主的 `zstd`。金额缺失会显式报告。DSH 的 headless 命令支持原生会话，仓库尚无 DSH 经 MCP 认领、提交并跨机恢复的同等验收。 |

上述 CC/Codex 验证覆盖两个真实客户端在**一台**物理机上的交接。多机验收还应观察两台机器各自登录后连接同一控制面，同一任务只被一个有效认领者执行，旧租约的回执可识别，另一台能拿到相同产物进行验收，timeline 最终只有一条结案。macOS 能当宿主客户端。`anc apply` 的 cc-connect 托管装载目前实现于 Windows 和 Linux。[宿主接入记录](../../runtime/README.md) · [宿主记录格式](../../runtime/internal/harness/harnesses.json) · [装载平台判断](../../runtime/apply.go)
