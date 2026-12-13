# 每一刀都带作者：谁 · 哪个 harness · 哪个模型

> 同一个人换一个模型，判断可能完全不同；同一个问题，Claude 和 GPT 给的结论也不一样。
> 只记「谁记的」等于把「用了什么脑子」丢了。所以每一条留痕都带一个小后缀。

## 一、小后缀

```
[alice · dsh · DeepSeek V4.1 Flash]
```

三段：**人/agent** · **harness** · **模型（公司 + 版本）**。空的那段不占位。

## 二、落在哪

timeline 的每一行：

```json
{"id":"t-…","by":"dshbot","harness":"dsh","model":"DeepSeek V4.1 Flash","title":"记一刀"}
```

`anc timeline add` 输出里也带一行：

```
作者     [dshbot · dsh · DeepSeek V4.1 Flash]
```

## 三、怎么来的

自动探测（不猜、探测不到就留空）：

| 顺序 | 来源 | 认谁 |
|---|---|---|
| 1 | `DSH_SESSION_ID` + 会话记录 | DSH |
| 2 | 本仓库最近的 Codex rollout → `~/.codex/config.toml` | Codex |
| 3 | `ANTHROPIC_MODEL` | Claude Code |

显式覆盖：`anc timeline add … --harness codex --model "GPT-6.3 Astra"`。

模型 id → 公司+版本的映射在 `internal/prov` 与 `dev/agent-model.sh` **两处**，
改一处要同步另一处（有测试钉住前者）。

## 四、提交署名用同一套口径

```
Co-Authored-By: DeepSeek V4.1 Flash <noreply@deepseek.com>
```

只写型号版本 + 厂商域名（不带括号 id、不带公司前缀、不写人名），见
[COMMIT-MODEL.md](COMMIT-MODEL.md)。

## 五、落点覆盖（2026-12-14）

| 记录 | 字段 | 自动填 | 追溯时可见 |
|---|---|---|---|
| timeline 行 | `harness` / `model` | `timeline add` | `case trace` 的「作者」行 |
| audit 行（哈希链账本） | `harness` / `model` | `audit.Append` | `audit` 查询 / 账本原文 |
| 经验对象 | `harness` / `model` | `experience add` | 经验正文与 `SKILL.md` 的 `model:` |
| wiki 页 | `compacted_by`（暂时只有人） | — | 页面 frontmatter |

`case trace` 现在会直接打出这一刀的作者：

```
anc case trace /vault prov-1
  作者    [dshbot · dsh · DeepSeek V4.1 Flash]
```

## 六、还没做的（如实）

- wiki 页的作者三件套（现在只有 `compacted_by`，没有模型）
- 模型版本变了、旧记录不会自动更新 —— 留痕记的是当时那一刀
- 探测在容器/无配置环境里会留空（不猜），要精确就显式 `--model`
