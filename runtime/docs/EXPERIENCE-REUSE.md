# 经验回流：怎么记「这条经验真的被用过」

> 为什么单独一份台账：`experiences/ledger.jsonl` 记的是**状态机**（谁提、谁批、谁部署），
> 只能说明「这条经验被生产出来了」；**组织能力**看的是它后来**被用过没有**。
> 把「部署」当「复用」，指标就会永远好看。

## 1. 台账

`<vault>/experiences/usage.jsonl`，一行一次使用：

```json
{"at":"2026-12-14T23:11:57+08:00","id":"exp-q3-diff","by":"bob","task":"T-EXP-USE","note":"","harness":"dsh","model":"DeepSeek V4.1 Flash"}
```

- 只有 **deployed** 的经验能被记「用过」（没部署的不在 skill 里，多半是引用错 id）
- 同一 `(id, task)` 重复记只留一条 —— `task settle` 会重投，不能重复计数
- `harness` / `model` 自动探测（与提交署名同一口径）

## 2. 三个入口

```bash
# 结账时声明用了哪条经验（推荐 —— 任务与经验在一条记录里绑定）
anc task settle <vault> <task> --by bob --experience exp-q3-diff --commit <sha>

# 单独记一次使用
anc experience use --vault <vault> --id exp-q3-diff --by bob --task T-EXP-USE

# 看这刀用了哪些经验（case trace 读 refs 里的 exp:<id>）
anc case trace <vault> T-EXP-USE
```

`settle --experience` 会做两件事：记 usage + 往 refs 里并 `exp:<id>`。
所以 `case trace` 能显示「经验」行，`org-audit.py` 的 M2 能算出「被任务用过几次」。

## 3. 判据

| 指标 | 怎么算 | 当前 |
|---|---|---|
| M2 经验回流率 | deployed 经验里被**后续任务**（带 task 的 usage）用过的比例 | 1/4（demo） |
| 怎么算「复用」 | ONLY `usage.jsonl`；部署物引用（SKILL.md / ledger / persona）**不算** | — |

## 4. 还差什么

- 把 usage 从 demo 任务推到真实业务任务（现在只有 `T-EXP-USE` 一条）
- 经验**部署**这一步还不走 `anc approvals`（现在只走 `experience approve`）——决策账本里看不到「谁批了这条经验」
- 六格字段仍 0/4
