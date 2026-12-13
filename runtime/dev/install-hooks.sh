#!/usr/bin/env bash
# 把仓库里的 git hook 装进 .git/hooks（只做符号链接，不复制内容）。
#
#   bash dev/install-hooks.sh          # 安装
#   bash dev/install-hooks.sh --check  # 只检查
set -euo pipefail
root="$(git rev-parse --show-toplevel)"
hooks="$root/.git/hooks"
src="$root/runtime/dev/hooks"
[ -d "$src" ] || src="$root/dev/hooks"
mkdir -p "$hooks"
rc=0
for f in "$src"/*; do
  [ -f "$f" ] || continue
  name="$(basename "$f")"
  dst="$hooks/$name"
  if [ "${1:-}" = "--check" ]; then
    if [ -L "$dst" ] && [ "$(readlink "$dst")" = "$f" ]; then
      echo "✅ $name"
    else
      echo "❌ $name 未安装（或指向别处）"; rc=1
    fi
    continue
  fi
  ln -sf "$f" "$dst"
  chmod +x "$f"
  echo "已安装 $name → $f"
done
exit $rc
