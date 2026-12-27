#!/bin/sh
set -eu
cd "$(dirname "$0")/.."

# 独立项目、测试凭据和临时端口。重建只复用本次测试卷。
project="yechuan-smoke-$(openssl rand -hex 6)"
backup=$(mktemp)
MYSQL_PASSWORD=$(openssl rand -hex 32)
MYSQL_ROOT_PASSWORD=$(openssl rand -hex 32)
SMOKE_PASSWORD=$(openssl rand -hex 24)
YECHUAN_SETUP_CODE=$(openssl rand -hex 16)
YECHUAN_STORAGE_KEY=$(openssl rand -hex 32)
export YECHUAN_STORAGE_KEY
export YECHUAN_SECURE_COOKIE=false YECHUAN_SETUP_CODE SMOKE_PASSWORD MYSQL_PASSWORD MYSQL_ROOT_PASSWORD YECHUAN_PORT=0 YECHUAN_SEED_DEMO=false REVISION=smoke
# 不继承部署环境的对象存储、桶或访问密钥。临时数据库端口只绑定回环地址。
export YECHUAN_MYSQL_PORT=0 YECHUAN_STORAGE_DRIVER=mysql YECHUAN_COS_BUCKET= YECHUAN_COS_REGION= YECHUAN_COS_PREFIX=yechuan
export YECHUAN_COS_SECRET_ID= YECHUAN_COS_SECRET_KEY= YECHUAN_COS_SESSION_TOKEN=
compose() { docker compose --env-file /dev/null -f compose.yaml -f compose.dev.yaml -p "$project" "$@"; }
cleanup() {
  rm -f "$backup"
  compose down --volumes
  docker image rm "$project-app:smoke" >/dev/null || true
}
trap cleanup EXIT
sql() {
  compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysql --default-character-set=utf8mb4 -u yechuan -D yechuan -Nse "$1"' sh "$1"
}
start() {
  compose up --no-build -d --wait --wait-timeout 120
  endpoint="http://$(compose port app 4180)"
  curl -fsS "$endpoint/healthz" | grep -q '"ok"'
  curl -fsS "$endpoint/readyz" | grep -q '"ready"'
  curl -fsS "$endpoint/" | grep -q '页川'
  test "$(curl -sS -X POST -o /dev/null -w '%{http_code}' "$endpoint/api/demo")" = 405
  compose exec -T app sh -ec 'test "$(id -u)" != 0 && ! command -v node && test -s /app/licenses/LICENSE && test -s /app/licenses/THIRD_PARTY_NOTICES.txt'
}
compose build app
start
test "$(curl -fsS "$endpoint/api/demo")" = "[]"
test "$(sql 'SELECT COUNT(*) FROM demo_documents')" = 0
test "$(sql 'SELECT COUNT(*) FROM search_folders')" = 0
test "$(sql 'SELECT COUNT(*) FROM share_links')" = 0
test "$(sql 'SELECT COUNT(*) FROM share_visits')" = 0
test "$(sql 'SELECT COUNT(*) FROM book_imports')" = 0
test "$(sql 'SELECT COUNT(*) FROM book_import_parts')" = 0
test "$(sql 'SELECT COUNT(*) FROM storage_objects')" = 0
test "$(sql 'SELECT COUNT(*) FROM storage_settings WHERE singleton=1 AND version=0 AND sealed_config IS NULL')" = 1
test "$(sql 'SELECT COUNT(*) FROM ai_policy WHERE enabled=0 AND version=1')" = 1
test "$(sql 'SELECT COUNT(*) FROM ai_calls')" = 0
test "$(sql 'SELECT COUNT(*) FROM comment_threads')" = 0
test "$(sql 'SELECT COUNT(*) FROM comment_replies')" = 0
test "$(sql 'SELECT COUNT(*) FROM storage_migrations')" = 0
test "$(sql 'SELECT COUNT(*) FROM storage_migration_items')" = 0
test "$(curl -sS -o /dev/null -w '%{http_code}' "$endpoint/api/admin/storage/migrations")" = 401
compose exec -T app sh -ec 'test "${#YECHUAN_STORAGE_KEY}" = 64'
compose exec -T db sh -ec 'test -z "${YECHUAN_STORAGE_KEY:-}"'
echo '空库迁移通过，默认无示例。'
export YECHUAN_SEED_DEMO=true
compose run --rm --no-deps migrate
test "$(sql 'SELECT COUNT(*) FROM demo_documents')" = 6
curl -fsS "$endpoint/api/demo" | grep -q '组件通信指南'
node scripts/team-smoke.mjs "$endpoint"
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="node.replace"')" -gt 0
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="search_folder.create"')" -gt 0
test "$(sql 'SELECT COUNT(*)>0 FROM audit_log')" = 1
# 仅在临时库注入审计失败，同一操作号应能重试且只提交一次。
sql "RENAME TABLE audit_log TO paused_audit"
node scripts/team-smoke.mjs "$endpoint" audit-failure
sql "RENAME TABLE paused_audit TO audit_log"
node scripts/team-smoke.mjs "$endpoint" audit-retry
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE result <> "success"')" = 0
test "$(sql 'SELECT COUNT(*) FROM comment_threads')" = 5
test "$(sql 'SELECT COUNT(*) FROM comment_replies')" = 5
test "$(sql 'SELECT COUNT(*) FROM comment_threads t WHERE t.reply_count<>(SELECT COUNT(*) FROM comment_replies r WHERE r.thread_id=t.id)')" = 0
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="comment.create"')" = 5
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="comment.reply"')" = 5
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="comment.resolve"')" = 3
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="comment.reopen"')" = 1
echo '文集与评论审计失败回滚、原操作重试、回复计数与重复提交拦截通过。'
# 只在隔离测试库中暂停原件表，确保导入末尾失败时先前写入及去重记录也完整回滚。
before=$(sql 'SELECT COUNT(*) FROM node_versions')
sql "RENAME TABLE book_import_parts TO paused_import_parts"
node scripts/team-smoke.mjs "$endpoint" import-failure
sql "RENAME TABLE paused_import_parts TO book_import_parts"
test "$(sql 'SELECT COUNT(*) FROM node_versions')" = "$before"
node scripts/team-smoke.mjs "$endpoint" import-retry
test "$(sql 'SELECT COUNT(*) FROM book_imports')" = 4
test "$(sql 'SELECT COUNT(*) FROM book_import_parts')" = 6
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="book.import"')" = 4
echo '原件入库失败后文集、草稿和操作号回滚与重试通过。'
# 编辑器、分享、MrDoc 导入和两次 ZIP 回导各包含一张图片和一个附件。
test "$(sql 'SELECT COUNT(*) FROM assets')" = 10
test "$(sql 'SELECT COUNT(*) FROM storage_objects')" = 0
test "$(sql 'SELECT COUNT(*) FROM assets WHERE OCTET_LENGTH(content)=0')" = 0
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="asset.upload"')" = 10
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="share.create"')" = "$(sql 'SELECT COUNT(*) FROM share_links')"
test "$(sql 'SELECT COUNT(*) FROM audit_log WHERE action="share.revoke"')" = "$(sql 'SELECT COUNT(*) FROM share_links WHERE revoked=1')"
sql "UPDATE demo_documents SET title='持久化验证🌱' WHERE id='component'"
curl -fsS "$endpoint/api/demo" | grep -q '持久化验证🌱'
compose stop db
curl -fsS "$endpoint/healthz" | grep -q '"ok"'
for path in /readyz /api/demo; do
  test "$(curl -sS -o /dev/null -w '%{http_code}' "$endpoint$path")" = 503
done
echo '示例入库、中文及四字节字符、数据库中断检查通过。'
compose down
start
test "$(sql 'SELECT COUNT(*) FROM demo_documents')" = 6
curl -fsS "$endpoint/api/demo" | grep -q '持久化验证🌱'
node scripts/team-smoke.mjs "$endpoint" restart
node scripts/team-smoke.mjs "$endpoint" isolation
node scripts/connector-smoke.mjs "$endpoint"
echo '应用与数据库重建通过，重复迁移未覆盖原数据。'

# 使用刚创建的隔离测试实例，另建空库恢复，避免覆盖原库。
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump --hex-blob -u yechuan --no-tablespaces --single-transaction --set-gtid-purged=OFF --default-character-set=utf8mb4 yechuan' >"$backup"
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e "CREATE DATABASE restore_test"'
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot --default-character-set=utf8mb4 restore_test' <"$backup"
count=$(compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -Nse "SELECT COUNT(*) FROM restore_test.demo_documents a JOIN yechuan.demo_documents b ON a.id=b.id AND BINARY a.body=BINARY b.body AND BINARY a.title=BINARY b.title"')
test "$count" = 6
echo '独立空库备份恢复通过。'

test "$(sql 'SELECT COUNT(*) FROM node_versions')" -gt 0
expected=$(sql 'SELECT COUNT(*) FROM node_versions')
restored=$(compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -Nse "SELECT COUNT(*) FROM restore_test.node_versions"')
matches=$(compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -Nse "SELECT COUNT(*) FROM yechuan.node_versions a JOIN restore_test.node_versions b ON a.node_id=b.node_id AND a.version=b.version AND BINARY a.body=BINARY b.body AND BINARY a.title=BINARY b.title"')
echo "文档版本数，源库 ${expected}，恢复库 ${restored}，逐条一致 ${matches}"
test "$expected" = "$restored"
test "$expected" = "$matches"
users=$(sql 'SELECT COUNT(*) FROM users')
credentials=$(compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -Nse "SELECT COUNT(*) FROM yechuan.users a JOIN restore_test.users b ON a.id=b.id AND a.salt=b.salt AND a.password_hash=b.password_hash"')
test "$users" = "$credentials"
echo '团队文档快照恢复通过。'
folders=$(sql 'SELECT COUNT(*) FROM search_folders')
test "$folders" -gt 0
restored_folders=$(compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -Nse "SELECT COUNT(*) FROM yechuan.search_folders a JOIN restore_test.search_folders b ON a.id=b.id AND a.user_id=b.user_id AND a.space_id=b.space_id AND a.book_id <=> b.book_id AND a.version=b.version AND BINARY a.name=BINARY b.name AND BINARY a.query_text=BINARY b.query_text AND a.slot=b.slot"')
test "$folders" = "$restored_folders"
echo '智能文件夹归属、查询条件及范围恢复通过。'
for table in users spaces space_members books account_policy share_links share_versions share_members share_visits book_imports book_import_parts comment_threads comment_replies; do
  test "$(sql "SELECT COUNT(*) FROM $table")" -gt 0
  # 校验所有列，不把链接、口令摘要或访问凭据输出到日志。
  compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -Nse "CHECKSUM TABLE yechuan.$1,restore_test.$1"' sh "$table" |
    awk 'NR==1 {a=$2} END {exit !(NR==2 && a ~ /^[0-9]+$/ && a==$2)}'
done
echo '分享链接、版本、成员、访问记录、评论与回复、迁移报告与原件分段恢复通过。'
test "$(sql 'SELECT COUNT(*) FROM version_assets')" -gt 0
assets=$(compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -Nse "SELECT COUNT(*) FROM yechuan.assets a JOIN restore_test.assets b ON a.id=b.id AND a.node_id=b.node_id AND a.author_id=b.author_id AND BINARY a.name=BINARY b.name AND a.media_type=b.media_type AND a.content=b.content"')
links=$(compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -Nse "SELECT COUNT(*) FROM yechuan.version_assets a JOIN restore_test.version_assets b USING(node_id,version,asset_id)"')
test "$assets" = "$(sql 'SELECT COUNT(*) FROM assets')"
test "$links" = "$(sql 'SELECT COUNT(*) FROM version_assets')"
echo '图片和附件原始字节、版本引用恢复通过。'
# 新版不接受单团队库原地升级。验证显式拒绝、原数据保留且未写入任何新表。
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e "CREATE DATABASE unscoped; GRANT ALL ON unscoped.* TO yechuan@\"%\"; CREATE TABLE unscoped.books(id INT PRIMARY KEY); INSERT INTO unscoped.books VALUES(73);"'
if compose run --rm --no-deps -e MYSQL_DATABASE=unscoped migrate >"$backup" 2>&1; then
  echo "旧库不应自动建立新空间"
  exit 1
fi
grep -q '旧版单团队数据库' "$backup"
test "$(sql 'SELECT id FROM unscoped.books')" = 73
test "$(sql 'SELECT COUNT(*) FROM information_schema.tables WHERE table_schema="unscoped"')" = 1
echo '旧单团队库拒绝原地改写验证通过。'
# 使用旧版已有的两张演示表单独验证升级，不复用空库迁移的业务表。
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e "CREATE DATABASE legacy; GRANT ALL ON legacy.* TO yechuan@\"%\"; CREATE TABLE legacy.demo_documents LIKE yechuan.demo_documents; INSERT INTO legacy.demo_documents SELECT * FROM yechuan.demo_documents; CREATE TABLE legacy.demo_seeds LIKE yechuan.demo_seeds; INSERT INTO legacy.demo_seeds SELECT * FROM yechuan.demo_seeds;"'
compose run --rm --no-deps -e MYSQL_DATABASE=legacy migrate
test "$(sql 'SELECT COUNT(*) FROM legacy.users')" = 0
test "$(sql 'SELECT COUNT(*) FROM legacy.nodes')" = 0
test "$(sql 'SELECT COUNT(*) FROM legacy.comment_threads')" = 0
test "$(sql 'SELECT COUNT(*) FROM legacy.comment_replies')" = 0
test "$(sql 'SELECT COUNT(*) FROM legacy.search_folders')" = 0
test "$(sql 'SELECT COUNT(*) FROM legacy.share_links')" = 0
test "$(sql 'SELECT title FROM legacy.demo_documents WHERE id="component"')" = "持久化验证🌱"
test "$(sql 'SELECT COUNT(*) FROM legacy.book_imports')" = 0
test "$(sql 'SELECT COUNT(*) FROM legacy.storage_objects')" = 0
test "$(sql 'SELECT COUNT(*) FROM legacy.storage_settings WHERE version=0')" = 1
test "$(sql 'SELECT COUNT(*) FROM legacy.storage_migrations')" = 0
test "$(sql 'SELECT COUNT(*) FROM legacy.storage_migration_items')" = 0
test "$(sql 'SELECT COUNT(*) FROM legacy.connector_grants')" = 0
echo '旧版示例库独立升级通过。'
# 在保留团队文档的独立库中演练新增附件表，不对已有团队版本改写正文。
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e "CREATE DATABASE team_legacy; GRANT ALL ON team_legacy.* TO yechuan@\"%\";"'
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_PASSWORD" mysqldump --hex-blob -u yechuan --no-tablespaces --single-transaction --set-gtid-purged=OFF --default-character-set=utf8mb4 --ignore-table=yechuan.connector_events --ignore-table=yechuan.connector_staged --ignore-table=yechuan.connector_grants --ignore-table=yechuan.connector_limits --ignore-table=yechuan.connector_templates --ignore-table=yechuan.connector_policy --ignore-table=yechuan.ai_policy --ignore-table=yechuan.ai_settings --ignore-table=yechuan.ai_restrictions --ignore-table=yechuan.ai_calls --ignore-table=yechuan.comment_threads --ignore-table=yechuan.comment_replies --ignore-table=yechuan.assets --ignore-table=yechuan.version_assets --ignore-table=yechuan.search_folders --ignore-table=yechuan.share_links --ignore-table=yechuan.share_members --ignore-table=yechuan.share_versions --ignore-table=yechuan.share_visits --ignore-table=yechuan.book_imports --ignore-table=yechuan.book_import_parts --ignore-table=yechuan.storage_objects --ignore-table=yechuan.storage_settings --ignore-table=yechuan.storage_migration_items --ignore-table=yechuan.storage_migrations yechuan' >"$backup"
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot --default-character-set=utf8mb4 team_legacy' <"$backup"
sql "ALTER TABLE team_legacy.audit_log DROP COLUMN result"
compose run --rm --no-deps -e MYSQL_DATABASE=team_legacy migrate
test "$(sql 'SELECT COUNT(*) FROM team_legacy.audit_log WHERE result="success"')" = "$(sql 'SELECT COUNT(*) FROM audit_log')"
test "$(sql 'SELECT COUNT(*) FROM team_legacy.ai_policy WHERE enabled=0 AND version=1')" = 1
test "$(sql 'SELECT COUNT(*) FROM team_legacy.ai_settings')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.comment_threads')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.comment_replies')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.assets')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.version_assets')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.search_folders')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.share_links')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.node_versions a JOIN yechuan.node_versions b ON a.node_id=b.node_id AND a.version=b.version AND BINARY a.body=BINARY b.body AND BINARY a.title=BINARY b.title')" = "$expected"
test "$(sql 'SELECT COUNT(*) FROM team_legacy.book_imports')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.book_import_parts')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.storage_objects')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.storage_settings WHERE version=0')" = 1
test "$(sql 'SELECT COUNT(*) FROM team_legacy.storage_migrations')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.storage_migration_items')" = 0
test "$(sql 'SELECT COUNT(*) FROM team_legacy.connector_policy WHERE version=1')" = 1
test "$(sql 'SELECT COUNT(*) FROM team_legacy.connector_events')" = 0
echo '多空间库补建编辑器、分享及迁移记录验证通过。'

# 新建空库，用正式 SDK 和隔离的模拟传输重复验证登录、分享、原件和 ZIP。
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e "CREATE DATABASE cos_test; GRANT ALL ON cos_test.* TO yechuan@\"%\";"'
compose run --rm --no-deps -e MYSQL_DATABASE=cos_test migrate
db_addr=$(compose port db 3306)
# 使用真实 HTTP 登录、平台策略、空间密钥和模型替身，不发送外部请求。
compose exec -T db sh -ec 'MYSQL_PWD="$MYSQL_ROOT_PASSWORD" mysql -uroot -e "CREATE DATABASE ai_test; GRANT ALL ON ai_test.* TO yechuan@\"%\";"'
compose run --rm --no-deps -e MYSQL_DATABASE=ai_test migrate
(
  cd apps/api
  export MYSQL_HOST=127.0.0.1 MYSQL_PORT="${db_addr##*:}" MYSQL_USER=yechuan MYSQL_DATABASE=ai_test YECHUAN_AI_SMOKE=1
  go test -race -count=1 -timeout=3m ./cmd/yechuan -run '^TestAISmoke$'
)
ai_checksum=$(sql 'CHECKSUM TABLE ai_test.ai_settings,ai_test.ai_policy,ai_test.ai_restrictions,ai_test.ai_calls')
compose run --rm --no-deps -e MYSQL_DATABASE=ai_test migrate
test "$ai_checksum" = "$(sql 'CHECKSUM TABLE ai_test.ai_settings,ai_test.ai_policy,ai_test.ai_restrictions,ai_test.ai_calls')"
echo 'AI 写作、排版、授权及模型设置持久化验证通过。'
(
  cd apps/api
  export MYSQL_HOST=127.0.0.1 MYSQL_PORT="${db_addr##*:}" MYSQL_USER=yechuan MYSQL_DATABASE=cos_test YECHUAN_COS_SMOKE=1
  go test -race -count=1 -timeout=4m ./cmd/yechuan -run '^TestCOSSmoke$'
)
# 升级重跑不能修改后台已保存的配置。仅核对存储配置密文和版本，不输出凭据。
before_settings=$(sql 'SELECT CONCAT(version,"-",SHA2(sealed_config,256)) FROM cos_test.storage_settings WHERE singleton=1 AND version=2')
test -n "$before_settings"
test "$(sql 'SELECT COUNT(*) FROM cos_test.storage_migrations WHERE status="completed"')" -gt 0
test "$(sql 'SELECT COUNT(*) FROM cos_test.storage_migrations WHERE active=1')" = 0
migration_checksum=$(sql 'CHECKSUM TABLE cos_test.storage_migrations,cos_test.storage_migration_items')
compose run --rm --no-deps -e MYSQL_DATABASE=cos_test migrate
test "$(sql 'SELECT CONCAT(version,"-",SHA2(sealed_config,256)) FROM cos_test.storage_settings WHERE singleton=1')" = "$before_settings"
test "$migration_checksum" = "$(sql 'CHECKSUM TABLE cos_test.storage_migrations,cos_test.storage_migration_items')"
echo '双向迁移、存量快照、取消、服务重建、逐文件校验、失败重试和任务历史保留通过。'
echo '真实 MySQL 与模拟 COS 的授权读写、分享、导入导出、失败回滚、混合存储、后台切换、连接测试、密钥保护、重启和重复迁移检查通过。'
