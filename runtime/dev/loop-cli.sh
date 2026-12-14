#!/usr/bin/env bash
# loop-cli.sh —— 两个 agent 用**纯 CLI** 跑一圈闭环（不需要 MCP）。
#
# 一条链：A 侧入队 → B 侧 pull → B 侧干活 → B 侧 ack → A 侧 settle
#        → 蒸馏候选 → 出草稿 → 人确认 → 生效 → 岗位声明 → 另一侧上下文可见 → 效果盘点
#
# 用法：dev/loop-cli.sh <vault> [--hot 127.0.0.1:6379] [--a dshbot] [--b codexbot]
# 前置：热层（Redis）在跑；vault 里这两个 agent 已在 agents.md 登记。
set -euo pipefail

VAULT="${1:?用法: dev/loop-cli.sh <vault> [--hot host:port] [--a 谁] [--b 谁]}"
shift || true
HOT="${ANC_HOT_ADDR:-127.0.0.1:6379}"
A="dshbot"
B="codexbot"
while [ $# -gt 0 ]; do
  case "$1" in
    --hot) HOT="$2"; shift 2 ;;
    --a) A="$2"; shift 2 ;;
    --b) B="$2"; shift 2 ;;
    *) echo "不认识的参数：$1"; exit 2 ;;
  esac
done

BIN="${ANC_BIN:-$(command -v anc || true)}"
[ -n "${BIN}" ] || { echo "找不到 anc：设 ANC_BIN=/path/to/anc"; exit 2; }
export ANC_HOT_ADDR="${HOT}"

step() { printf '\n\033[1m== %s ==\033[0m\n' "$*"; }

STAMP="$(date +%H%M%S)"
TITLE="[${A}→${B}] 补 Q3 对账差异明细 ${STAMP}"
step "① $A 侧入队（交给 ${B}）"
"${BIN}" task add "${VAULT}" --to "${B}" --title "$TITLE" --by "${A}" --domain trade \
  --accept "contract.md 里出现 3 笔差异与金额" | tail -3

step "② $B 侧 pull"
OUT="$("${BIN}" task pull "${VAULT}" --who "${B}" --json)"
TID="$(printf '%s' "$OUT" | python3 -c 'import sys,json;d=json.load(sys.stdin);print(d["tasks"][0]["id"])')"
echo "领到 ${TID}"

step "③ $B 侧干活（这一圈用追加文件代替真实工作）"
printf '\n## Q3 对账差异（%s）\n\n- 差异 1：12,400 元（发票号 A-118）\n- 差异 2：8,900 元（发票号 A-121）\n- 差异 3：3,200 元（发票号 A-130）\n' "$(date +%F)" >> "${VAULT}/contract.md"
tail -4 "${VAULT}/contract.md"

step "④ $B 侧 ack（只改热层状态）"
"${BIN}" task ack "${VAULT}" "${TID}" --who "${B}" --status done --note "三笔差异已补进 contract.md" | tail -2

step "⑤ $A 侧 settle（落 timeline + 清队列；**必须带 id**）"
"${BIN}" task settle "${VAULT}" "${TID}" --by "${A}" --status done \
  --note "验收通过：3 笔差异与金额都在" --refs "contract.md#Q3-对账差异" | head -6

step "⑥ 蒸馏候选"
"${BIN}" distill ls "${VAULT}" | grep -A 2 "${TID}" | head -3 || true

step "⑦ 出草稿（只写 skills/_drafts，不发布）"
"${BIN}" distill draft "${VAULT}" "${TID}" --name "exp-q3-diff-${STAMP}" | tail -4

step "⑧ 人确认 → 生效（这一圈直接走 experience 对象）"
"${BIN}" experience add --vault "${VAULT}" --id "exp-q3-diff-${STAMP}" --title "对账差异补进合同" \
  --claim "把差异按发票号+金额列成三行，附在合同末尾" --scope "trade/对账" \
  --from "case:${TID}" --by "${A}" >/dev/null
"${BIN}" experience propose --vault "${VAULT}" --id "exp-q3-diff-${STAMP}" --by "${A}" --domain trade --why "可复用" | tail -3
"${BIN}" approvals decide "${VAULT}" "exp-approve-exp-q3-diff-${STAMP}" --by bob --signal approve --why "可复用" | tail -3
"${BIN}" experience approve --vault "${VAULT}" --id "exp-q3-diff-${STAMP}" --by bob --why "可复用" \
  --approval "exp-approve-exp-q3-diff-${STAMP}" | tail -1
"${BIN}" experience deploy --vault "${VAULT}" --id "exp-q3-diff-${STAMP}" --by bob | tail -1

step "⑧.5 岗位声明（把新技能挂到 manager 的 skills 上）"
python3 - "$VAULT" "exp-q3-diff-${STAMP}" <<'PY2'
import sys
vault, name = sys.argv[1], sys.argv[2]
p = vault + "/roles/manager/persona.md"
s = open(p).read()
if name not in s:
    if "skills: [" in s:
        s = s.replace("skills: [", "skills: [%s, " % name, 1).replace(", ]", "]", 1)
    else:
        s = s.replace("skills:", "skills: [%s]" % name, 1)
    open(p, "w").write(s)
print("已声明", name)
PY2

step "⑨ 岗位声明后，$B 侧上下文里看得到正文"
"${BIN}" context pack "${VAULT}" --who "${B}" 2>/dev/null \
  | python3 -c 'import sys,json;print(json.dumps(json.load(sys.stdin).get("skills"),ensure_ascii=False))'

step "⑩ 效果盘点"
"${BIN}" effect "${VAULT}" | head -8

echo
echo "✅ 一圈跑完：入队→pull→干活→ack→settle→蒸馏→确认→生效→可见→效果"
