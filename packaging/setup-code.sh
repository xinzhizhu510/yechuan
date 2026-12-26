#!/bin/sh
set -eu
cd "$(dirname "$0")"
test -s .env || { echo '请先运行 sh install.sh' >&2; exit 1; }
sed -n 's/^YECHUAN_SETUP_CODE=//p' .env
