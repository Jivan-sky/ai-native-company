#!/usr/bin/env bash
# commit-model-check.sh —— 提交里的模型 id 和"这次真实用的模型"对不对得上。
#
# 用途：让另一个 agent（比如 GPT/Codex）提交后当场核对，而不是靠人眼看。
#
#   bash dev/commit-model-check.sh              # 查 HEAD
#   bash dev/commit-model-check.sh <sha>        # 查某一条
#   bash dev/commit-model-check.sh --expect gpt-6.3-astra
#
# 退出码：0 一致；1 不一致；2 用法/读不到。
set -u
here="$(cd "$(dirname "$0")" && pwd)"
script="$here/agent-model.sh"

expect=""
sha="HEAD"
while [ $# -gt 0 ]; do
  case "$1" in
    --expect) expect="$2"; shift 2 ;;
    *) sha="$1"; shift ;;
  esac
done

actual_id="$("$script" --id 2>/dev/null || true)"
[ -n "$actual_id" ] || { echo "❌ 探测不到当前模型（agent-model.sh 返回空）"; exit 2; }

msg="$(git log -1 --format=%B "$sha" 2>/dev/null)" || { echo "❌ 读不到提交 $sha"; exit 2; }
trailer="$(printf '%s\n' "$msg" | grep -i '^Co-Authored-By:' | tail -1)"
if [ -z "$trailer" ]; then
  echo "❌ $sha 没有 Co-Authored-By 署名"; exit 1
fi
claim="$(printf '%s\n' "$trailer" | sed -n 's/.*(\([^)]*\)).*/\1/p')"
if [ -z "$claim" ]; then
  echo "❌ 署名里没有模型 id（括号里的那个）"; echo "   ${trailer}"; exit 1
fi

want="${expect:-$actual_id}"
echo "提交    $sha"
echo "署名    $trailer"
echo "声称    $claim"
echo "实际    ${want}（本机探测）"
if [ "$claim" = "$want" ]; then
  echo "✅ 一致"
  exit 0
fi
echo "❌ 不一致：署名写的是 ${claim}，这台机器这次用的是 ${want}"
echo "   要么 hook 没跑（ANC_NO_TRAILER=1？），要么模型换过而署名没更新"
exit 1
