# AntiGravity 接入：现在到哪、还差什么（2026-12-13 实测）

> 结论先行：**没有"读日志"级别的接入；但"参与 loop"这一级今天就能用。**
> 下面三级是分级的，不是全有或全无。

## 一、本机实测到的三样东西

| 在哪 | 是什么 | 能干什么 |
|---|---|---|
| `~/.gemini/antigravity/bin/agentapi` | 官方 CLI：`new-conversation` / `send-message` / `get-conversation-metadata` | **无头驱动**它：给一句话，起一个新会话 |
| `~/.gemini/antigravity/pricing_ledger_v1.json` | 每次调用一条：模型 / 输入 / 输出 / 缓存 / 思考 token | 算用量与成本（字段与 trail 的账同构） |
| `~/.gemini/antigravity/conversation_summaries.db` | SQLite，会话摘要（不是逐轮对话） | 找会话 id / 标题，**没有逐轮 transcript** |

**关键差异**：CC / Codex / DSH 都落逐轮 jsonl，trail 能逐轮归账；
AntiGravity 落的是 **SQLite 摘要 + 账本**，没有 jsonl。所以 trail 对它只能报"读不到原生记录"。

## 二、三级接入（现在到哪一级）

### L1 CLI 参与 loop —— ✅ 今天就能用

AntiGravity 的 agent 只要会跑 shell，就能和 Codex / DSH 一样接进同一条 loop：

```bash
anc agent beat <vault> antigravity-bot --status running --task <id> --note "在改 X"
anc task pull <vault> --who antigravity-bot --json
anc context pack <vault> --who antigravity-bot      # 开工前拿上下文
anc task ack <vault> <id> --who antigravity-bot --status done --note "…"
anc task settle <vault> <id> --by <验收人> --status done
```

在 `agents.md` 里登记：`| agybot | AntiGravity 会话 | … | trade | antigravity | Read, Bash | manager | <owner> |`

驱动 AntiGravity 本身（可选）：`agentapi new-conversation --model=pro "<prompt>"`。

### L2 用量/成本读 —— ✅ 已接（`anc usage`）

`pricing_ledger_v1.json` 每次调用都有模型与四类 token，**金额是它自己算的**（`costUSD`）。
已接成 `anc usage`：

```bash
anc usage --days 7              # 按天：调用数 / 输入 / 输出 / 缓存读 / 金额
anc usage --by-model            # 按模型
anc usage --json                # 给看板/归档
```

实测（本机账本 v1.0.0，29 次调用）：

```
日期          调用      输入      输出     缓存读   金额(USD)
2026-12-06     19    347736     9477    871048    0.6580
2026-12-09     10    499478    35572    127735    1.0256
合计           29    847214    45049    998783    1.6836
```

口径：**没有金额的调用单列 `unpriced`**，不当 0 元；坏条目计数报出，不静默丢。

### L3 逐轮轨迹读 —— ⬜ 不做（无数据源）

没有 jsonl transcript。要"逐轮看到它想了什么"，只能：
- 用 `agentapi` 自己把对话导出（如果它支持），或
- 从 SQLite 摘要 + 账本近似还原（只能到"哪几次调用"，到不了"每一轮说了什么"）

**这一级不做**，理由：近似还原出来的轨迹会被误当成完整证据（比没有更危险）。

## 二点五、接入形态：**只做被动接入**（2026-12-13 拍）

AntiGravity **自己来拿活**，ANC 不调用 `agentapi` 去驱动它。

| 做 | 不做 |
|---|---|
| agent 侧跑 `anc task pull / ack / settle / agent beat` | ANC 主动 `agentapi new-conversation` 派活 |
| `anc usage` 读它的账 | 由 ANC 决定它用哪个模型、花多少钱 |
| `agents.md` 里声明 `harness=antigravity` | 把 AntiGravity 变成 ANC 托管的下游执行器 |

理由是两条现在**没有答案**的问题：主动驱动时「这次会话谁付钱」「谁批准它动手」。
等这两条有答案，再谈主动驱动。

agent 侧的被动接入就这四条：

```bash
anc agent beat <vault> <slug> --status running --task <id> --note "在改 X"
anc task pull  <vault> --who <slug> --json
anc context pack <vault> --who <slug>
anc task ack   <vault> <id> --who <slug> --status done --note "…"
```

## 三、为什么先登记、不先写读取器

- 登记了，`agents.md` 就能声明 `harness=antigravity`，`org check` 不会把它当未知口径；
- 没写读取器时，`anc trail --harness antigravity` **如实报"读不到"**（不是 0 消耗）——
  这条纪律与另外四家一致（静默少报和假绿是同一类错误）。
- 读取器要等 **ledger 字段稳定**（它带 `version: 1.0.0`，还在变），现在写等于给一个会漂的格式上锁。

## 四、和其他五家的对照

| harness | 逐轮轨迹 | 用量/成本 | loop 参与 |
|---|---|---|---|
| claude | ✅ jsonl | ✅ record | ✅ CLI/MCP |
| codex | ✅ jsonl | ⚠️ 无金额（只用量） | ✅ CLI/MCP |
| dsh | ✅ jsonl.zstd | ⚠️ 无价格表 | ✅ CLI/MCP |
| openclaw | ✅ jsonl | ✅ record | ✅ CLI |
| codebuddy | ✅ jsonl | ⚠️ 无金额 | ✅ CLI |
| **antigravity** | ❌ 无 | ⚠️ ledger（未接） | ✅ **CLI（已验证能跑命令）** |
