# 备份、恢复与升级

只想离线阅读几篇文章，可以[导出文集](08-import-export.md)。要在另一台服务器恢复账号、权限、历史版本、评论和附件，需要整站备份。**先在隔离环境恢复成功，再安排正式升级。**

## 一份可恢复的备份包含什么

| 保留的内容                     | 为什么需要                                                                         |
| ------------------------------ | ---------------------------------------------------------------------------------- |
| MySQL 一致性备份               | 包含文档版本、成员关系、评论、分享、配置、文件位置和仍在库内的附件                 |
| 对象存储副本与清单             | 只要还有文件在 COS，恢复数据库后仍需读到原对象。切回 MySQL 也可能存在未迁回的文件  |
| 原部署配置和密钥               | 包括原 `YECHUAN_STORAGE_KEY`。新生成的主密钥无法解密旧配置。请与数据库备份分开保管 |
| 镜像版本、Compose 编排和项目名 | 确认恢复时使用相同版本，升级时仍指向原数据卷                                       |

转储可能包含有效会话和分享凭据。限制备份目录和副本的访问权限，另存一份加密的异地副本。请勿提交到公开仓库或把备份放在 Web 可访问目录里。

## 备份数据库

以下示例适用于仓库源码版的默认 Compose 服务名和库名。若部署时用了指定的项目名、配置文件或环境文件，请在每条命令中沿用原参数。1Panel 用户请先核对编排目录和实际服务名。先用 `docker compose ps -a` 确认目标，再操作。

安排维护时段，暂停新增写入，确认没有进行中的文件迁移。若启用了 COS，在同一维护窗口保存对象副本和清单。随后在项目目录运行以下命令。它会在当前用户主目录下创建独立备份目录，只有导出成功且文件非空才会得到 `yechuan.sql`。

```sh
(
  set -eu
  umask 077
  backup_dir=$(mktemp -d "$HOME/yechuan-backup.XXXXXXXX")
  docker compose exec -T db sh -ec '
    MYSQL_PWD="$MYSQL_PASSWORD" mysqldump -u yechuan \
      --single-transaction --hex-blob --no-tablespaces \
      --set-gtid-purged=OFF --default-character-set=utf8mb4 \
      --skip-add-drop-table yechuan
  ' < /dev/null > "$backup_dir/yechuan.sql.partial"
  test -s "$backup_dir/yechuan.sql.partial"
  mv "$backup_dir/yechuan.sql.partial" "$backup_dir/yechuan.sql"
  printf '%s\n' "$backup_dir/yechuan.sql"
)
```

记录输出路径、时间、应用版本和源库统计。若命令失败，检查磁盘空间、数据库状态和账号权限。不要把 `.partial` 文件当作完整备份使用。

## 在隔离实例中验证恢复

建议使用独立测试主机，禁止外部用户访问恢复演练实例。使用与备份匹配的应用版本和编排配置，指定**全新的项目名、空数据卷和独立端口**。恢复前隔离生产 COS 的写入权限，检查备份中是否有会自动继续的迁移任务。不要让演练实例向真实服务发起写操作。

1. 准备隔离实例的部署配置，保留与备份匹配的原主密钥。在新实例的项目目录执行 `docker compose up -d --wait db`，暂不启动 `app` 或 `migrate`。
2. 在该实例的项目目录中核对 `docker compose ps -a`，确认只有演练数据库在运行。把下方路径换为已经复制到测试主机上的备份文件。
3. 脚本会先检查目标库是否为空。有任何表时立即停止，不要清空已有库。请核对当前目录、项目名和数据卷。

```sh
(
  set -eu
  backup_file="$HOME/yechuan-backup.替换为实际目录/yechuan.sql"
  test -s "$backup_file"
  table_count=$(docker compose exec -T db sh -ec '
    MYSQL_PWD="$MYSQL_PASSWORD" mysql -u yechuan -D yechuan -Nse \
      "SELECT COUNT(*) FROM information_schema.tables WHERE table_schema=DATABASE()"
  ' < /dev/null)
  test "$table_count" = 0 || { echo "请改用独立空库"; exit 1; }
  docker compose exec -T db sh -ec '
    MYSQL_PWD="$MYSQL_PASSWORD" mysql -u yechuan --default-character-set=utf8mb4 yechuan
  ' < "$backup_file"
)
```

4. 在演练实例中核对文档数量、历史版本、附件大小和摘要。按原版本的[安装与部署](../install.md)步骤启动迁移和应用。已有账号的备份应显示登录页。若出现首次初始化页，先检查项目名、数据库和卷，避免创建新管理员掩盖问题。
5. 用已有账号检查私人文集和团队权限，打开一篇带图片的历史版本，下载附件和导入原件。检查公开分享及撤销状态。恢复旧备份会把链接状态和剩余访问次数也恢复到备份时刻。
6. 记录演练结果。恢复过程中出现错误时，保留原备份，查明原因后换用另一套干净的演练资源重试。

## 正式升级

1. 核对发行版说明和兼容范围。早期单团队库无法直接原地升级到多空间版，请新建独立实例，保留旧服务和数据。
2. 通知编辑者保存修改并暂停写入。完成上面的备份和演练，保留当前镜像与配置。
3. 对兼容版本，保持正式实例的项目名、数据卷和原主密钥不变，按发行版说明更新应用并执行迁移。预构建包在新目录解压，安全复制原 `.env`，核对 `COMPOSE_PROJECT_NAME` 和数据卷映射后运行 `sh install.sh`。源码版在切换到目标版本后执行 `make up`，由编排先运行迁移，再启动应用。
4. 运行 `docker compose ps -a`。确认数据库和应用健康，迁移服务成功退出。通过实际入口请求 `/readyz`，确认返回 `ready`，再测试登录、搜索、保存、发布、附件访问和撤销分享。
5. 通过验证后再恢复写入。升级失败时先暂停切换，核对旧镜像能否读取当前表结构。结构不兼容时，使用升级前的整套备份在独立实例恢复，并评估恢复点之后的新增数据。

## 从 v0.1.0 升级到 v0.2.0

独立迁移命令会增加六张外部助手表。使用 1Panel 已有的 MySQL 时，先确认迁移任务可以在页川库建表。若出现 MySQL 1142，请核对报错的操作和迁移账号权限，保留原应用和备份，修正后重新执行迁移。日常应用账号可继续只用读写权限。

新装或首次升级后，MCP 和开放 API 都保持关闭。需要接入时先核对[平台与团队策略](11-administration.md)。从备份恢复后，先检查已有连接，撤销不再使用的授权，再开放入口。回退到 v0.1.0 前先停用两个入口，保留新增表，旧版本无法处理待确认的提案。

[上一篇 · 账号与平台管理](11-administration.md) · [返回手册](README.md) · [下一篇 · 常见问题](13-faq.md)
