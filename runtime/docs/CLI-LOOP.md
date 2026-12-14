# 两个 agent 用 CLI 跑同一圈闭环

> 目的：不装 MCP、不写代码，**两个 agent 各自在自己终端里跑 CLI**，就能在同一条 loop 上协作。
> 一侧是 DSH（当前会话），另一侧是 Codex。身份在真相源里：`agents.md` 写 `dshbot` / `codexbot`。

## 一、谁跑什么（两侧分工）

| 步骤 | 谁执行 | 命令 |
|---|---|---|
| ① 入队 | A 侧（dshbot） | `anc task add <vault> --to codexbot --title … --by dshbot --accept …` |
| ② pull | **B 侧（Codex）** | `anc task pull <vault> --who codexbot --json` |
| ③ 干活 | **B 侧（Codex）** | 改文件 / 跑命令（ANC 不管） |
| ④ ack | **B 侧（Codex）** | `anc task ack <vault> <id> --who codexbot --status done --note …` |
| ⑤ settle | A 侧（dshbot） | `anc task settle <vault> <id> --by dshbot --status done --note … --refs …` |
| ⑥ 蒸馏候选 | 任意 | `anc distill ls <vault>` |
| ⑦ 草稿 | 任意（不落盘） | `anc distill draft <vault> <case> --name <技能名>` |
| ⑧ 确认+生效 | 人（bob） | `anc experience propose` → `approvals decide` → `experience approve --approval` → `deploy` |
| ⑨ 岗位声明 | 人 | 在 `roles/<岗位>/persona.md` 的 `skills:` 里加一行 |
| ⑩ 另一侧可见 | **B 侧** | `anc context pack <vault> --who codexbot` |

**关键接缝只有三处**：队列（热层）、timeline（真相源）、skills（岗位声明）。
两侧不需要互相调用，也不需要共享会话。

## 二、两个容易踩的坑（本次实验撞到的）

1. **`task ack` 只改热层，不落 timeline。** 真正"这件事办完了"的记录来自
   `task settle <vault> <id>`——**必须带 id**，只写 `<vault>` 会打用法、什么都不发生（静默不报错）。
2. **技能名要唯一。** `distill draft --name` 撞已有正式技能会直接拒（"已经有正式技能正文"）。
   实验脚本用 `exp-q3-diff-<HHMMSS>` 避免踩这个。

## 二点五、自动绑定：任务 ↔ 会话 ↔ 提交（2026-12-13）

三条命令各自带一样，结账时自动并进 `refs`，`anc case trace` 就能串起来：

```bash
anc task pull <vault> --who codexbot --session codex-live-777   # 会话
anc agent beat <vault> codexbot --session codex-live-777        # 心跳也能报
anc task settle <vault> <id> --by dshbot --commit <sha>         # 提交
```

settle 之后 refs 里会有 `session:codex-live-777 commit:<sha>`，
`anc case trace <vault> <id>` 直接显示会话与提交。

**提交不自动猜 HEAD**：结账常发生在提交之前，猜出来会绑到上一次提交。
所以 `--commit` 必须显式给；没给就在 gaps 里留着"没提交指针"。

## 三、可复跑

```bash
# 前置：Redis 起着；vault 里 agents.md 有 dshbot / codexbot
docker start anc-hot-redis
ANC_BIN=/tmp/ancbin/anc-run bash dev/loop-cli.sh /tmp/loop-cli \
  --hot 127.0.0.1:6379 --a dshbot --b codexbot
```

一条命令跑完十步，结尾打印 `✅ 一圈跑完`。

## 四、实测（2026-12-13，本机）

```
① dshbot 入队 → ② codexbot pull 领到 t-1797…
③ codexbot 写 contract.md（三笔差异）
④ codexbot ack done
⑤ dshbot settle：落 timeline/2026-12.dshbot.jsonl，热层清走
⑥ distill ls 认这条 case 为候选
⑦ distill draft → skills/_drafts/exp-q3-diff-113131.md（1,361 字节）
⑧ approve → deploy → skills/exp-q3-diff-113131/SKILL.md v1
⑨ manager 声明后：codexbot 的 context pack 里出现
   [{name: exp-q3-diff-113131, where: skills/exp-q3-diff-113131/SKILL.md}]
⑩ effect：被 1 个岗位采纳
```

## 五、这套接入没覆盖的

- **Codex 侧的"真 Codex"**：实验里 `codexbot` 由脚本代跑 CLI 命令。
  真 Codex 接进来只需要它自己执行 ②③④ 三条命令（同一 vault、同一 Redis）。
- **并发**：两个 agent 同时 pull 同一队列没测（`pull` 有租约与 fence，但没压过）
- **断线重连**：agent 拉走任务后失联，靠 `lease` 过期回收；没实测时间窗
