#!/bin/sh
set -eu
cd "$(dirname "$0")"
umask 077
docker compose version >/dev/null
arch=$(docker info --format '{{.Architecture}}')
case "$arch" in
  amd64|x86_64) arch=amd64 ;;
  arm64|aarch64) arch=arm64 ;;
  *) echo "暂不支持该 Docker 架构" >&2; exit 1 ;;
esac
if [ "$arch" != "$(cat ARCH)" ]; then
  echo "请下载适用于 $arch 的安装包" >&2
  exit 1
fi
if [ ! -e .env ]; then
  project="yechuan-$(openssl rand -hex 5)"
  sh scripts/init-env.sh
  printf 'COMPOSE_PROJECT_NAME=%s\nYECHUAN_SECURE_COOKIE=false\n' "$project" >> .env
elif ! grep -Eq '^COMPOSE_PROJECT_NAME=[a-z0-9][a-z0-9_-]*$' .env; then
  echo '请先在 .env 中核对原部署的 COMPOSE_PROJECT_NAME 和数据库卷。' >&2
  exit 1
fi
unset COMPOSE_PROJECT_NAME COMPOSE_FILE
docker compose config --quiet
docker image load -i image.tar
docker compose up -d --no-build --wait --wait-timeout 180
echo "页川已就绪。首次使用请在安装目录运行 sh setup-code.sh，端口见下方。"
docker compose port app 4180
