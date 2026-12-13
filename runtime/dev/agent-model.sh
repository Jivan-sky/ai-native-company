#!/usr/bin/env bash
# agent-model.sh —— 说出**当前这个 agent 实际用的模型**，给 Co-Authored-By 用。
#
# 为什么要有它：Claude Code 自己会把 "Claude Opus 5.5" 写进 trailer，
# 而 Codex / DSH 只写 "GPT-6" / "DeepSeek" —— 同一个仓库里两种精度，读历史的人分不清
# 到底跑的是哪个版本。这个脚本把「真实模型 id」从各自的本机配置/会话记录里读出来。
#
# 用法：
#   bash dev/agent-model.sh            # 打印 "OpenAI GPT-6.3 Astra (gpt-6.3-astra)"
#   bash dev/agent-model.sh --trailer  # 打印完整的 Co-Authored-By 行
#
# 覆盖：ANC_CO_AUTHOR="..." 直接指定，优先于一切探测。
set -u

mode="display"
case "${1:-}" in
  --trailer) mode="trailer" ;;
  --id)      mode="id" ;;
  --apply)   mode="apply" ;;
esac

display_of() {
  # 显示名 = **公司 + 型号**：署名要回答"这是谁家的模型"。
  # 只写产品名（Claude / GPT）会让读的人以为那就是公司。
  case "$1" in
    # 型号以模型目录为准（deepseek-flash 在 dsh 里显示为 DeepSeek-V4.1-Flash）。
    deepseek-flash)    echo "DeepSeek V4.1 Flash" ;;
    deepseek-v4-flash) echo "DeepSeek V4 Flash" ;;
    deepseek-v4)       echo "DeepSeek V4" ;;
    gpt-6.3-astra)     echo "OpenAI GPT-6.3 Astra" ;;
    gpt-6.3)           echo "OpenAI GPT-6.3" ;;
    gpt-6)             echo "OpenAI GPT-6" ;;
    claude-opus-5-5)   echo "Anthropic Claude Opus 5.5" ;;
    claude-opus-5)     echo "Anthropic Claude Opus 5" ;;
    claude-fable-5)    echo "Anthropic Claude Fable 5" ;;
    claude-fable-5.1)  echo "Anthropic Claude Fable 5.1" ;;
    gemini-*)          echo "Google ${1}" ;;
    glm-*)             echo "Zhipu ${1}" ;;
    kimi-*)            echo "Moonshot ${1}" ;;
    *)                 echo "" ;;
  esac
}

info=""

# 1) 显式覆盖
if [ -n "${ANC_CO_AUTHOR:-}" ]; then
  info="$ANC_CO_AUTHOR"
fi

# 2) DSH：从当前会话记录里读最后一条真实模型
if [ -z "$info" ] && [ -n "${DSH_SESSION_ID:-}" ] && [ -n "${DSH_HOME:-}" ]; then
  sess=$(find "$DSH_HOME/sessions" -maxdepth 2 -type d -name "$DSH_SESSION_ID" 2>/dev/null | head -1)
  f="$sess/session.v4.jsonl.zstd"
  if [ -f "$f" ] && command -v zstd >/dev/null 2>&1; then
    id=$(zstd -dc "$f" 2>/dev/null | grep -o '"model":"[^"]*"' | tail -1 | sed 's/.*:"//; s/"$//')
    if [ -n "$id" ]; then
      d=$(display_of "$id"); [ -n "$d" ] || d="$id"
      info="$d ($id)"
    fi
  fi
fi

# 3) Codex：先看**当前仓库**最近的 rollout（真实用过的模型），再看 config.toml
#    为什么不能只读 config：Codex 可以按次 -m 覆盖；config 是"默认"，不是"这次用的"。
if [ -z "$info" ] && [ -d "${CODEX_HOME:-$HOME/.codex}/sessions" ]; then
  # 路径要同时比「物理路径」与「逻辑路径」：macOS 上 /tmp 是 /private/tmp 的软链，
  # git 给的是 /private/tmp/...，而 Codex 记录里写的是 /tmp/... —— 只比一种会漏。
  repo="$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
  repo_phys="$(cd "$repo" 2>/dev/null && pwd -P || echo "$repo")"
  newest=""
  while IFS= read -r f; do
    cwd=$(head -c 4000 "$f" 2>/dev/null | grep -o '"cwd":"[^"]*"' | head -1 | sed 's/.*:"//; s/"$//')
    [ -n "$cwd" ] || continue
    # 两边都归一成物理路径再比：macOS 的 /tmp 是 /private/tmp 的软链，
    # git 给 /private/tmp/...，记录里写 /tmp/... —— 只比字面会漏。
    cwd_phys="$(cd "$cwd" 2>/dev/null && pwd -P || echo "$cwd")"
    case "$cwd_phys" in
      "$repo_phys"|"$repo_phys"/*) newest="$f"; break ;;
    esac
    case "$cwd" in
      "$repo"|"$repo"/*) newest="$f"; break ;;
    esac
  done < <(ls -t "${CODEX_HOME:-$HOME/.codex}"/sessions/*/*/*/rollout-*.jsonl 2>/dev/null | head -40)
  if [ -n "$newest" ]; then
    id=$(tail -c 300000 "$newest" 2>/dev/null | grep -o '"model":"[^"]*"' | sed 's/.*:"//; s/"$//' | grep -v '^codex-auto-review$' | tail -1)
    if [ -n "$id" ]; then
      d=$(display_of "$id"); [ -n "$d" ] || d="$id"
      info="$d ($id)"
    fi
  fi
fi
if [ -z "$info" ] && [ -f "${CODEX_HOME:-$HOME/.codex}/config.toml" ]; then
  id=$(grep -E '^model[[:space:]]*=' "${CODEX_HOME:-$HOME/.codex}/config.toml" 2>/dev/null | head -1 | sed 's/.*=[[:space:]]*"//; s/".*//')
  if [ -n "$id" ]; then
    d=$(display_of "$id"); [ -n "$d" ] || d="$id"
    info="$d ($id)"
  fi
fi

# 4) Claude Code：它自己会写，这里只在被显式要求时给一个兜底
if [ -z "$info" ] && [ -n "${ANTHROPIC_MODEL:-}" ]; then
  d=$(display_of "$ANTHROPIC_MODEL"); [ -n "$d" ] || d="$ANTHROPIC_MODEL"
  info="$d ($ANTHROPIC_MODEL)"
fi

if [ -z "$info" ]; then
  info="未知模型 (unknown-model)"
fi

# 邮箱域跟着**厂商**走：GPT 的署名写 anthropic.com 是误导（读的人会以为这条是 Claude 写的）
vendor_domain() {
  case "$1" in
    claude*)             echo "anthropic.com" ;;
    gpt*|o1*|o3*|o4*|codex*) echo "openai.com" ;;
    deepseek*)           echo "deepseek.com" ;;
    gemini*|gemma*)      echo "google.com" ;;
    glm*|chatglm*)       echo "zhipuai.cn" ;;
    kimi*|moonshot*)     echo "moonshot.cn" ;;
    *)                   echo "localhost" ;;   # 不认识就不冒充任何厂商
  esac
}
model_id="$(echo "$info" | sed -n 's/.*(\([^)]*\))$/\1/p')"
domain="$(vendor_domain "$model_id")"

if [ "$mode" = "apply" ] && [ -n "${2:-}" ]; then
  python3 - "$2" "$info" "$domain" <<'PY2'
import re, sys
path, detected, domain = sys.argv[1], sys.argv[2], sys.argv[3]

# 厂商 → (公司名, 邮箱域)。只用于「显示哪家公司」，不写任何人名。
VENDOR = [
    (("claude",),              "Anthropic", "anthropic.com"),
    (("gpt", "o1", "o3", "o4", "codex"), "OpenAI", "openai.com"),
    (("deepseek",),            "DeepSeek",  "deepseek.com"),
    (("gemini", "gemma"),      "Google",    "google.com"),
    (("glm", "chatglm"),       "Zhipu",     "zhipuai.cn"),
    (("kimi", "moonshot"),     "Moonshot",  "moonshot.cn"),
]
def vendor_of(mid):
    for prefixes, name, dom in VENDOR:
        if any(mid.startswith(p) for p in prefixes):
            return name, dom
    return None, None

LINE = re.compile(r'^\s*Co-Authored-By:\s*(?P<disp>.*?)\s*(?:\((?P<id>[a-z0-9.\-]+)\))?\s*<(?P<mail>[^>]+)>\s*$', re.I)
AI   = re.compile(r'^\s*Co-Authored-By:\s*(Anthropic|Claude|OpenAI|GPT|DeepSeek|Google|Gemini|Zhipu|GLM|Kimi|Moonshot|AI|Assistant)\b', re.I)

def canonical(existing_line):
    """已有精确 id → 以它为准，只把显示名规范成「公司 + 型号」、邮箱换成厂商域。"""
    m = LINE.match(existing_line)
    if not m or not m.group("id"):
        return None
    disp, mid = m.group("disp").strip(), m.group("id")
    company, dom = vendor_of(mid)
    if company is None:
        return None
    # 去掉可能已经写了的公司前缀，避免 "Anthropic Anthropic ..."
    for _, name, _ in VENDOR:
        if disp.startswith(name + " "):
            disp = disp[len(name) + 1:]
            break
    return f"Co-Authored-By: {company} {disp} ({mid}) <noreply@{dom}>"

body = open(path).read()
lines = body.splitlines()
idx = [i for i, l in enumerate(lines) if AI.match(l)]
want = f"Co-Authored-By: {detected} <noreply@{domain}>"
if idx:
    canon = canonical(lines[idx[-1]])
    if canon:
        want = canon
    for i in idx:
        lines[i] = want
    seen = False
    out = []
    for l in lines:
        if AI.match(l):
            if seen:
                continue
            seen = True
        out.append(l)
    lines = out
else:
    if lines and lines[-1].strip() != "":
        lines.append("")
    lines.append(want)
open(path, "w").write("\n".join(lines) + "\n")
PY2
  exit 0
fi

case "$mode" in
  trailer) echo "Co-Authored-By: $info <noreply@$domain>" ;;
  id)      echo "$info" | sed -n 's/.*(\([^)]*\))$/\1/p' ;;
  *)       echo "$info" ;;
esac
