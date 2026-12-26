#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
version="v$(node -p 'require("./package.json").version')"
case "$(docker info --format '{{.Architecture}}')" in
  arm64|aarch64) arch=arm64 ;;
  amd64|x86_64) arch=amd64 ;;
  *) exit 1 ;;
esac
dir=$(mktemp -d "${TMPDIR:-/tmp}/yechuan-check.XXXXXXXX")
app="$dir/yechuan-$version"
tar -C "$dir" -xzf "output/release/yechuan-$version-linux-$arch.tar.gz"
unset COMPOSE_PROJECT_NAME COMPOSE_FILE
export YECHUAN_PORT=0 YECHUAN_SEED_DEMO=false YECHUAN_STORAGE_DRIVER=mysql YECHUAN_SECURE_COOKIE=false
# 安装程序只读取新目录中的随机凭据。清理前核对这次创建的项目名。
unset MYSQL_PASSWORD MYSQL_ROOT_PASSWORD YECHUAN_SETUP_CODE YECHUAN_STORAGE_KEY
cleanup() {
  if [ -s "$app/.env" ]; then
    project=$(sed -n 's/^COMPOSE_PROJECT_NAME=//p' "$app/.env")
    if printf '%s\n' "$project" | grep -Eq '^yechuan-[a-f0-9]{10}$'; then
      (cd "$app" && docker compose -p "$project" down --volumes)
    fi
  fi
  rm -rf "$dir"
}
trap cleanup EXIT
(cd "$app" && sh install.sh)
address=$(cd "$app" && docker compose port app 4180)
sh "$app/setup-code.sh" | node scripts/check-release.mjs "http://$address"
