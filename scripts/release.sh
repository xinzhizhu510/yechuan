#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
version="v$(node -p 'require("./package.json").version')"
revision=${REVISION:-$(git rev-parse HEAD)}
out=output/release
mkdir -p "$out"
tmp=$(mktemp -d "${TMPDIR:-/tmp}/yechuan-release.XXXXXXXX")
trap 'rm -rf "$tmp"' EXIT
package="$tmp/yechuan-$version"
mkdir -p "$package/scripts"
cp packaging/install.sh packaging/setup-code.sh packaging/README.md LICENSE THIRD_PARTY_NOTICES.txt "$package/"
cp scripts/init-env.sh "$package/scripts/"
export COPYFILE_DISABLE=1
for arch in amd64 arm64; do
  image="yechuan:$version-$arch"
  docker buildx build --platform "linux/$arch" --provenance=false --load \
    --build-arg "REVISION=$revision" -t "$image" .
  test "$(docker image inspect "$image" --format '{{.Os}}/{{.Architecture}}')" = "linux/$arch"
  docker image save "$image" -o "$package/image.tar"
  echo "$arch" > "$package/ARCH"
  # 在编排文件中固定发行镜像。应用与迁移必须指向同一个版本。
  sed -e '/^    build:$/,/^        REVISION:/d' \
      -e "s|^  image: .*|  image: $image|" \
      -e '/^  db:$/a\
    restart: unless-stopped
' -e '/^  app:$/a\
    restart: unless-stopped
' compose.yaml > "$package/compose.yaml"
  if grep -q 'build:' "$package/compose.yaml"; then exit 1; fi
  MYSQL_PASSWORD=check MYSQL_ROOT_PASSWORD=check docker compose -f "$package/compose.yaml" config -q
  tar -C "$tmp" -czf "$out/yechuan-$version-linux-$arch.tar.gz" "yechuan-$version"
done
cd "$out"
set -- "yechuan-$version-linux-amd64.tar.gz" "yechuan-$version-linux-arm64.tar.gz" yechuan-guide.zip yechuan-guide.html
if command -v sha256sum >/dev/null; then
  sha256sum "$@" > SHA256SUMS
else
  shasum -a 256 "$@" > SHA256SUMS
fi
