#!/usr/bin/env bash
# 白泽官网预览站产物同步：把三个前端 dist 拷到 web/preview/ 对应目录。
# 本地与 CI(.github/workflows/pages.yml) 共用这一份，避免两处逻辑漂移。
# 处理三处历史坑：
#   1) desktop 的 index.html 用绝对路径 /icon.png —— 改相对并补拷 icon.png
#   2) mobile vite tree-shake 出未引用的空 chunk —— 只保留 index.html 真正引用的资源
#   3) float 的 vite base 是 /float/ —— 预览站挂在 /preview/float/，改相对路径
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

sync_one() {
  local dst="$1" src="$2"
  rm -rf "$dst/assets"
  mkdir -p "$dst/assets"
  cp -R "$src/assets/." "$dst/assets/"
  cp "$src/index.html" "$dst/index.html"
  # 只保留 index.html 实际引用的资源（清掉 tree-shake 空 chunk 等残留）
  for f in "$dst"/assets/*; do
    [ -e "$f" ] || continue
    b="$(basename "$f")"
    grep -qF "$b" "$dst/index.html" || rm -f "$f"
  done
}

# desktop
sync_one "$ROOT/web/preview/desktop" "$ROOT/desktop/webui/dist"
cp "$ROOT/desktop/webui/dist/icon.png" "$ROOT/web/preview/desktop/icon.png"
sed -i 's#href="/icon.png"#href="./icon.png"#' "$ROOT/web/preview/desktop/index.html"
# 品牌图标 bz-mark.png（public/ 产物在 dist 根，不在 assets/，需单独补拷）
[ -f "$ROOT/desktop/webui/dist/bz-mark.png" ] && cp "$ROOT/desktop/webui/dist/bz-mark.png" "$ROOT/web/preview/desktop/bz-mark.png"

# mobile
sync_one "$ROOT/web/preview/mobile" "$ROOT/mobile/webui/dist"
for extra in icon.svg manifest.webmanifest bz-mark.png; do
  [ -f "$ROOT/mobile/webui/dist/$extra" ] && cp "$ROOT/mobile/webui/dist/$extra" "$ROOT/web/preview/mobile/$extra"
done

# float
sync_one "$ROOT/web/preview/float" "$ROOT/desktop/float/dist"
sed -i 's#/float/assets/#./assets/#g' "$ROOT/web/preview/float/index.html"

echo "预览站产物已同步（desktop / mobile / float）"
