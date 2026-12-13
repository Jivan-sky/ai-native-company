#!/usr/bin/env bash
# agent-model.sh —— 说出**当前这个 agent 实际用的模型**，给 Co-Authored-By 用。
#
# 为什么要有它：Claude Code 自己会把 "Claude Opus 5.5" 写进 trailer，
# 而 Codex / DSH 只写 "GPT-6" / "DeepSeek" —— 同一个仓库里两种精度，读历史的人分不清
# 到底跑的是哪个版本。这个脚本把「真实模型 id」从各自的本机配置/会话记录里读出来。
#
# 用法：
#   bash dev/agent-model.sh            # 打印 "GPT-6.3 Astra (gpt-6.3-astra)"
#   bash dev/agent-model.sh --trailer  # 打印完整的 Co-Authored-By 行
#
# 覆盖：ANC_CO_AUTHOR="..." 直接指定，优先于一切探测。
set -u

trailer=0
[ "${1:-}" = "--trailer" ] && trailer=1

display_of() {
  case "$1" in
    # 显示名以「模型选择器里的名字」为准：deepseek-flash 这一路线上显示为
    # DeepSeek-V4.1-Flash（2026-12-13 从 dsh 的模型目录读到）。别按 id 猜版本。
    deepseek-flash)    echo "DeepSeek V4.1 Flash" ;;
    deepseek-v4-flash) echo "DeepSeek V4 Flash" ;;
    deepseek-v4)       echo "DeepSeek V4" ;;
    gpt-6.3-astra)     echo "GPT-6.3 Astra" ;;
    gpt-6.3)           echo "GPT-6.3" ;;
    gpt-6)             echo "GPT-6" ;;
    claude-opus-5-5)   echo "Claude Opus 5.5" ;;
    claude-fable-5)    echo "Claude Fable 5" ;;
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

# 3) Codex：从 ~/.codex/config.toml 读 model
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

if [ "$trailer" = "1" ]; then
  echo "Co-Authored-By: $info <noreply@anthropic.com>"
else
  echo "$info"
fi
