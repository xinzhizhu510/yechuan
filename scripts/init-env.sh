#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
umask 077
# 仅为缺失或留空的配置生成随机值，不改动已有主密钥或已建立的团队配置。
ensure_random_setting() {
  name=$1
  size=$2
  if grep -q "^${name}=$" .env; then
    value=$(openssl rand -hex "$size")
    tmp=$(mktemp "${TMPDIR:-/tmp}/yechuan-env.XXXXXX")
    trap 'rm -f "$tmp"' EXIT
    while IFS= read -r line || [ -n "$line" ]; do
      if [ "$line" = "$name=" ]; then
        printf '%s=%s\n' "$name" "$value"
      else
        printf '%s\n' "$line"
      fi
    done <.env >"$tmp"
    cat "$tmp" >.env
    rm -f "$tmp"
    trap - EXIT
  elif ! grep -q "^${name}=" .env; then
    value=$(openssl rand -hex "$size")
    printf '\n%s=%s\n' "$name" "$value" >>.env
  fi
}
if [ -e .env ]; then
  ensure_random_setting YECHUAN_SETUP_CODE 16
  ensure_random_setting YECHUAN_STORAGE_KEY 32
  echo "已保留现有数据库配置"
  exit 0
fi
set -C
root_password=$(openssl rand -hex 32)
app_password=$(openssl rand -hex 32)
cat >.env <<EOF_ENV
MYSQL_ROOT_PASSWORD=$root_password
MYSQL_PASSWORD=$app_password
YECHUAN_PORT=4180
YECHUAN_SETUP_CODE=$(openssl rand -hex 16)
YECHUAN_MYSQL_PORT=13306
YECHUAN_SEED_DEMO=${YECHUAN_SEED_DEMO:-false}
YECHUAN_STORAGE_KEY=$(openssl rand -hex 32)
YECHUAN_STORAGE_DRIVER=mysql
YECHUAN_COS_BUCKET=
YECHUAN_COS_REGION=
YECHUAN_COS_PREFIX=yechuan
YECHUAN_COS_SECRET_ID=
YECHUAN_COS_SECRET_KEY=
YECHUAN_COS_SESSION_TOKEN=
EOF_ENV
echo "已生成本地 .env，请与 MySQL 数据卷配套保管。"
