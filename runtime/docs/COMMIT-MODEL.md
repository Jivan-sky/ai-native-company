# 提交署名里的模型 id：怎么来、怎么核

> 目标：**每一条**提交都能回答「这次是哪个 agent、用什么模型写的」，
> 不靠人记，也不靠厂商名糊过去。

## 一、署名格式

```
Co-Authored-By: <厂商> <版本> (<模型 id>) <noreply@anthropic.com>
```

例：

```
Co-Authored-By: DeepSeek V4.1 Flash (deepseek-flash) <noreply@deepseek.com>
Co-Authored-By: OpenAI GPT-6.3 Astra (gpt-6.3-astra) <noreply@openai.com>
Co-Authored-By: Anthropic Claude Opus 5.5 (claude-opus-5-5) <noreply@anthropic.com>
```

**邮箱域按厂商**：Claude→anthropic.com、GPT→openai.com、DeepSeek→deepseek.com、
Gemini→google.com、智谱→zhipuai.cn、Kimi→moonshot.cn；**不认识的写 localhost，不冒充**。
（早期提交里 DeepSeek 的署名用了 anthropic.com，是模板遗留；历史不改。）

三段的读法：**公司**（Anthropic / OpenAI / DeepSeek）、**型号**、**模型 id**（机器可核）。
**只写公司，不写任何人名**（CEO、创始人都不出现）；显示名以模型目录为准，不按 id 猜版本。

升级规则：已有精确 id（如 CC 写的 `Claude Opus 5.5 (claude-opus-5-5)`）→ **保留 id**，
只补公司前缀与厂商邮箱；只有泛署名（`GPT-6` / `DeepSeek`）才整行替换。

## 二、自动写入（全局 hook）

```bash
git config --global core.hooksPath ~/.config/git/hooks   # 本机已设
```

行为：

| 仓库 | 行为 |
|---|---|
| 有 `runtime/dev/agent-model.sh` 或 `dev/agent-model.sh` | 每次提交自动写/纠正署名 |
| 别人的仓库（没有这个脚本） | 不动 |
| 仓库自带 `.git/hooks/*`（husky 等） | 全局钩子链式调用本地钩子，不吞 |

关掉：`ANC_NO_TRAILER=1 git commit …`，或 `git config --global --unset core.hooksPath`。

## 三、模型 id 从哪读（按优先级）

| 顺序 | 来源 | 覆盖谁 | 备注 |
|---|---|---|---|
| 1 | `ANC_CO_AUTHOR` | 任何人 | 手工覆盖，最高优先 |
| 2 | DSH 会话记录 `~/.dsh/sessions/<id>/session.v4.jsonl.zstd` | DSH | 读最后一条 `"model"` |
| 3 | Codex **本仓库最近的 rollout** `~/.codex/sessions/…/rollout-*.jsonl` | Codex | 按 `session_meta.cwd` 认领仓库；取最后一个非 `codex-auto-review` 的 model |
| 4 | Codex `~/.codex/config.toml` 的 `model` | Codex | **这是默认值，不是"这次用的"**；按次 `-m` 覆盖时会不准 |
| 5 | `ANTHROPIC_MODEL` | Claude Code | CC 自己也会写精确署名，钩子不会改它 |

## 四、核对准确度（换 agent 提交后必做）

```bash
bash runtime/dev/commit-model-check.sh           # 查 HEAD
bash runtime/dev/commit-model-check.sh <sha>     # 查某一条
bash runtime/dev/commit-model-check.sh --expect gpt-6.3-astra
```

输出四行：提交 / 署名 / 声称的 id / 本机实际 id；一致退出 0，不一致退出 1。

实测（本机）：

```
提交    HEAD
署名    Co-Authored-By: DeepSeek V4.1 Flash (deepseek-flash) <noreply@anthropic.com>
声称    deepseek-flash
实际    deepseek-flash（本机探测）
✅ 一致
```

模拟 Codex 侧提交（清掉 DSH 环境变量）写出的署名：

```
Co-Authored-By: GPT-6.3 Astra (gpt-6.3-astra) <noreply@anthropic.com>
```

## 五、已知边界（如实）

1. **Codex 走 config 兜底时可能不准**：如果这次是 `codex -m 别的模型` 起的、且本仓库没有对应的 rollout，署名会写成 config 默认值。核对脚本在这种情况会报不一致——以它为准。
2. **旧提交不会改**：历史里的 `GPT-6` / `DeepSeek` 还在（改历史要 force-push）。
3. **模型换了但署名没换**：hook 只在提交时写一次；一个会话中途换模型，署名反映的是提交那一刻的探测结果。
4. **`git commit --no-verify` 会跳过 hook**：那种提交没有署名，核对脚本会报"没有 Co-Authored-By"。
5. **路径软链已处理**：macOS 的 `/tmp` 是 `/private/tmp` 的软链，git 与 Codex 记录写法不同 ——
   探测时两边都归一成物理路径再比（2026-12-13 修，有假 rollout 用例验证）。
6. **换机器要重装**：`~/.config/git/hooks` 是机器级配置，不随仓库走。
