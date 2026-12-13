# 本仓库的协作约定（Agent 必读）

> 优先级：用户当次指令 > 本文件 > 全局 `~/.dsh/AGENTS.md`。
> 本文件只写**本仓库特有的**约定，不重复全局守则。

## 1. 提交署名：写清**真实模型**，不要只写厂商

历史里已经出现过 `Co-Authored-By: GPT-6` 和 `Co-Authored-By: DeepSeek` ——
同一仓库两种精度，读历史的人分不清跑的是哪个版本（Claude Code 写的是 `Claude Opus 5.5`）。

**统一格式**（模型 id 放在括号里）：

```
Co-Authored-By: <显示名> (<模型 id>) <noreply@anthropic.com>
```

例：

```
Co-Authored-By: OpenAI GPT-6.3 Astra (gpt-6.3-astra) <noreply@openai.com>
Co-Authored-By: DeepSeek V4.1 Flash (deepseek-flash) <noreply@deepseek.com>
Co-Authored-By: Anthropic Claude Opus 5.5 (claude-opus-5-5) <noreply@anthropic.com>
```

**格式 = 公司 + 型号 (模型 id) + 厂商域名**：公司只写 Anthropic / OpenAI / DeepSeek 这类厂商名，
**不写任何人名**；邮箱域跟着厂商走（GPT 写 `anthropic.com` 是误导）。
不认识的模型写 `noreply@localhost`，不冒充任何厂商。

**怎么拿到**：

```bash
bash runtime/dev/agent-model.sh --trailer   # 探测当前 agent 的真实模型
bash runtime/dev/install-hooks.sh           # 装仓库级 hook（没设全局 hooksPath 时用）
```

本机已设**全局钩子**（`git config --global core.hooksPath ~/.config/git/hooks`）：

- 仓库里有 `runtime/dev/agent-model.sh` → 每次提交自动写/纠正署名
- 别人的仓库（没有这个脚本）→ **完全不动**
- 仓库自己的 `.git/hooks/*`（husky 之类）→ 全局钩子会**链式调用**，不会被吞掉
- 临时关：`ANC_NO_TRAILER=1 git commit …`

**核对（换 agent 提交后当场验）**：

```bash
bash runtime/dev/commit-model-check.sh          # 查 HEAD：署名里的模型 id 是否等于本机实际
bash runtime/dev/commit-model-check.sh <sha>    # 查某一条
```

一致 → 退出 0；不一致 → 退出 1，并打印"署名写的是什么、本机这次用的是什么"。
探测顺序：DSH 会话记录 → Codex 本仓库最近的 rollout → Codex config 默认值 → Claude `ANTHROPIC_MODEL`。

hook 的规则：已有精确署名 → 不动；只有泛署名（DeepSeek / GPT-6 / AI）→ 换成精确；
一行都没有 → 追加。临时关掉：`ANC_NO_TRAILER=1`。

**为什么用 hook 而不是靠自觉**：署名人手写两遍必然走样；能机器判的东西不要靠记忆。

## 2. 分支与合并

`feature/<主题>` 分支 → `merge --no-ff` 进 main → **删本地分支，同时删远端分支**
（`git push origin --delete <分支>`）。只删本地会让远端堆一列已合并的残枝。

## 3. 验证先行

合并前跑 `bash runtime/dev/dev.sh all`（gofmt / vet / test / 六目标交叉编译 / 烟测 / 脱敏 / authz）。
没亲手跑过的，不许在提交或回复里写成"已验证"。

## 4. 文档位置

- 规格与决策：`docs/SPEC/`
- 运行层设计：`runtime/DESIGN.md`
- 议题分诊与关单证据：`runtime/docs/ISSUE-TRIAGE.md`、`runtime/docs/ISSUE-CLOSEOUTS.md`
