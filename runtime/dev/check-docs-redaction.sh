#!/usr/bin/env bash
# 扫描 runtime 和 docs/SPEC 下的 Markdown 与 JSON。仅打印命中类型及文件行号。
# 用法：bash runtime/dev/check-docs-redaction.sh
set -euo pipefail

repo=$(cd "$(dirname "$0")/../.." && pwd)
cd "$repo"

# 两种扩展都检查本机路径，token 与客户名沿用原来的 Markdown 范围。
# awk 按文件读取，避免把命中行（可能含凭据）带进日志。
checks='
BEGIN {
  # 展开最小长度，使较旧 Linux awk 和 macOS awk 使用同一条正则。
  for (i = 0; i < 30; i++) prefix = prefix "[A-Za-z0-9]"
  token = "(ghp_" prefix "|sk-" prefix "[A-Za-z0-9][A-Za-z0-9])[A-Za-z0-9]*"
}
function has_user_path(line, user) {
  if (index(line, "regexp.MustCompile")) return 0
  while (match(line, /\/Users\/[A-Za-z0-9._-]+/)) {
    user = substr(line, RSTART + 7, RLENGTH - 7)
    if (user !~ /^(xxx|dev|anc-|x)/) return 1
    line = substr(line, RSTART + RLENGTH)
  }
  return 0
}
function report(reason, name) {
  if (++count[reason] > 20) return
  name = FILENAME
  gsub(token, "[已隐藏]", name)
  gsub(/[\r\n\t]/, "?", name)
  printf "%s:%d · %s\n", name, FNR, reason
}
{
  if (has_user_path($0)) report("疑似真实本机路径")
  if (FILENAME ~ /\.md$/) {
    if ($0 ~ token) report("疑似凭据")
    if ($0 ~ /(xiaoduoai|1yangai)/) report("疑似客户或内部系统名")
  }
}'

# 用同一条路径检查做自测，避免检查器失效时返回通过。
if [[ -z $(printf '%s\n' '/Users/realname/example' | awk "$checks") ]]; then
  echo "脱敏检查器自测失败" >&2
  exit 3
fi

scan_files() {
  # NUL 分隔以支持空格等文件名；跳过从工作区删除但仍在索引中的文件。
  git ls-files -z --cached --others --exclude-standard -- \
    'runtime/*.md' 'runtime/*.json' 'docs/SPEC/*.md' 'docs/SPEC/*.json' |
    while IFS= read -r -d '' file; do
      if [[ -f "$file" ]]; then printf '%s\0' "$file"; fi
    done
}

# /dev/null 使没有候选文件时 awk 在 BSD/GNU xargs 上都不会读取终端。
if ! findings=$(scan_files | xargs -0 awk "$checks" /dev/null); then
  echo "脱敏检查未完成，无法读取 Git 文件清单或文档" >&2
  exit 2
fi
if [[ -n "$findings" ]]; then
  printf '%s\n' "$findings"
  exit 1
fi
echo "✅ 脱敏检查通过（自测通过）"
