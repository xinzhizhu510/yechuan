#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
(cd apps/api && go build -o ../../.bin/yechuan ./cmd/yechuan)
# 本机开发仅连接独立 dev 项目，禁止从外部环境继承其他数据库地址。
compose_dev() { docker compose -p yechuan-dev -f compose.yaml -f compose.dev.yaml "$@"; }
compose_dev up -d --wait --wait-timeout 120 db
addr=$(compose_dev port db 3306)
export MYSQL_HOST=127.0.0.1 MYSQL_PORT="${addr##*:}" MYSQL_USER=yechuan MYSQL_DATABASE=yechuan
MYSQL_PASSWORD=${MYSQL_PASSWORD:-$(sed -n 's/^MYSQL_PASSWORD=//p' .env)}
export MYSQL_PASSWORD
YECHUAN_SETUP_CODE=${YECHUAN_SETUP_CODE:-$(sed -n 's/^YECHUAN_SETUP_CODE=//p' .env)}
export YECHUAN_SETUP_CODE
YECHUAN_SEED_DEMO=true .bin/yechuan migrate
# 只读取已知变量，不执行 .env。存储配置仅交给 Go 进程。
run_api() {
  for key in YECHUAN_STORAGE_KEY YECHUAN_STORAGE_DRIVER YECHUAN_COS_BUCKET YECHUAN_COS_REGION YECHUAN_COS_PREFIX YECHUAN_COS_SECRET_ID YECHUAN_COS_SECRET_KEY YECHUAN_COS_SESSION_TOKEN; do
    if ! printenv "$key" >/dev/null; then
      export "$key=$(sed -n "s/^$key=//p" .env)"
    fi
  done
  exec .bin/yechuan
}
if [ "${1:-}" = api ]; then
  run_api
fi
HOST=127.0.0.1 PORT=4180 run_api &
unset YECHUAN_STORAGE_KEY YECHUAN_COS_SECRET_ID YECHUAN_COS_SECRET_KEY YECHUAN_COS_SESSION_TOKEN
api_pid=$!
cleanup() {
  kill "$api_pid" 2>/dev/null || true
  wait "$api_pid" 2>/dev/null || true
}
trap cleanup EXIT
trap 'exit 130' INT TERM
# 4180 已被占用时避免让开发页面误连到其他服务。
sleep 1
kill -0 "$api_pid" 2>/dev/null || exit 1
npm run dev
