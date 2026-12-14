# 三级 Agent 协议：wiki 的写权限、接入面与分级

> 目的：把「上下文不断进来 → 有人清理 → 有人调配 → 有人收口」变成**可执行的分工**，
> 而不是一个越来越大的 markdown 堆。
>
> 一条铁律：**越往下游的 agent，写得越少。** 清理层只出提案，调配层只改路由，
> 收口层只写索引。三层都能改正文，wiki 三天就烂。

## 一、三层，各自的边界

| 层 | 名字 | 能写什么 | **不能**写什么 | 触发 |
|---|---|---|---|---|
| **L1 清理层** | janitor（子 agent） | 只出**提案**：`anc wiki scan` 的清单 + 建议压法 | 不写任何 wiki 正文；不碰 `roles/`、`skills/` | 每周定时 / 每次大批量接入后 |
| **L2 调配层** | curator（高一级 agent） | ① 用 `anc wiki compact --body-file` 落盘压缩正文 ② 决定页面**归哪个主题、给哪个岗位**（改 `roles/*/persona.md` 的 `skills:`、改索引分组） | 不发明知识；不改 `source`；不删页（只能标记陈旧） | janitor 出清单之后 |
| **L3 收口层** | synthesizer（主 agent） | ① 写 `_index.md`（`anc wiki index`）② 结集：把多个页面拼成当次任务的**知识包**（进 `context pack`） | 不直接改页面正文；不绕过 L2 落盘 | 每次任务开始 / 知识库改版 |

三层的权限落在**命令**上，不靠自觉：

```
janitor      →  anc wiki scan                  （只读）
curator      →  anc wiki compact --body-file   （写正文 + 归档旧版）
synthesizer  →  anc wiki index                 （只写 _index.md）
```

## 二、每层接什么

| 层 | 输入 | 输出 |
|---|---|---|
| janitor | ① 知识根里的页面 ② `anc trail` 的真实会话（谁在干什么） ③ `anc effect`（哪些经验没人用） | 问题清单：过长 / 无来源 / 陈旧 / 重复 |
| curator | janitor 的清单 + 模型压好的正文 + 岗位表 | 更新后的页面（旧版进 `.history`）+ 路由改动 |
| synthesizer | `_index.md` + `context pack` + 当前任务 | 知识包（给这一件事用） |

**接入什么数据**：会话（CC / Codex / DSH 的原生记录）、工单与飞书消息、客户文档、
`anc trail` 的失败与拒绝、`anc effect` 的陈旧标记。凡进 wiki 的，必须有 `source` 指回原件。

## 三、数据进来之后：怎么分量、分级

分三步，**全部确定性**（模型不参与打分；模型只在"怎么压/怎么讲"上出文本）：

### ① 归一（normalize）

- 一条事实 → 一页：**标题 + 一段结论 + 来源**；同一来源的多条合并成一页
- 页的 frontmatter：`title` / `source` / `version` / `reviewed_at`（可选 `stale_after_days`）
- 没有 `source` 的**不进 wiki**（`anc wiki scan` 会一直报 `no_source`）

### ② 分量（weight）—— 四个可核的信号

| 信号 | 取值 | 怎么算 |
|---|---|---|
| **来源数** | 1 / 2 / 3+ | 同一结论有多少独立出处 |
| **新鲜度** | 天数 | `now - reviewed_at` |
| **复用度** | 0 / 1+ | 有多少岗位在 `roles/*/persona.md` 里声明用它（`anc effect` 已有） |
| **风险面** | 低 / 高 | 结论涉及权限、钱、对外承诺 → 高（与 `anc division` 同一套序） |

**分档（不是分数，是档）**：

- **A 档（常青）**：来源 ≥2、复用 ≥1、风险低 → 进索引顶部，压缩时**保留细节**
- **B 档（在用）**：来源 1、90 天内复核 → 正常保留
- **C 档（待核）**：超 90 天没复核，或来源只剩 1 且无人用 → 标记 `stale`，**压缩时只留结论 + 来源**
- **D 档（退场）**：无人用 + 已被新页取代 → 不删，标 `superseded_by`，从索引里移出

> 为什么用档不用分数：分数会诱使人调权重；档只回答"这一页现在该不该信、该不该展开"。

### ③ 分级接待（tier → route）

进来之后先去哪，取决于它是"事实"还是"做法"：

```
事实（谁、什么时候、发生了什么）  → timeline / audit（不改；wiki 只引用）
做法（下次遇到同类怎么办）        → wiki 页 → 压成 skill → roles 声明 → context pack
判断（该不该、谁拍板）            → division / grants（人点头，不进 wiki）
```

**路由规则（确定性）**：页面挂在它所属业务域的 `data` 目录下；域的 `who` 岗位自动获得只读；
跨域要数据走「找谁」或 grant（与 #70 同一条口径）。

## 四、一轮完整循环

```
① 接入      trail 读 CC/Codex/DSH 的原生记录 → 失败与拒绝变成卡点（有 refs）
② 落下来    timeline 记一条 case；blocker/breakthrough 记事实
③ 蒸馏      distill draft 出草稿；check 拦不合格的（5 项失败就不许发布）
④ 人点头    experience propose → approvals decide → experience approve --approval → deploy（写 skills/）
⑤ 回流      岗位声明 skills → context pack 里拿得到正文
⑥ wiki      janitor scan → curator compact（旧版归档）→ synthesizer index
⑦ 周期      effect 看：哪些没人用（陈旧）、哪类卡点没减少
```

**每一环的产物都可回退**：`skills/.history`、`wiki/.history`、`timeline` 只追加、`audit` 哈希链。

## 五、调度（先手写，后自动化）

| 频率 | 谁 | 跑什么 |
|---|---|---|
| 每周 | janitor | `anc wiki scan` + `anc effect` → 提案列表（不落盘） |
| 每周 | curator | 审提案 → `anc wiki compact --body-file`（逐页） |
| 每月 | synthesizer | `anc wiki index` + 抽一页复核（A 档优先） |
| 每次任务 | synthesizer | `context pack` 取当次知识包 |

**不做自动落盘**：清理和压缩都会改真相源，自动改 = 没有责任人。调度只负责"把提案准备好"。
