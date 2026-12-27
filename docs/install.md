# 安装与部署

第一次试用建议先在本机启动，创建首位管理员，再考虑向团队开放。默认只监听 `127.0.0.1:4180`。两种方式都使用独立的 MySQL 8.4.8 服务和命名卷。首次运行需要能获取 MySQL 镜像。预构建包已包含页川应用镜像。

## 方式一 · 预构建包

需要 Docker Engine 和 Docker Compose v2 或更新版本、POSIX Shell、OpenSSL、tar。Windows 用户可以在已启用 Docker 集成的 WSL 中操作。先确认 Docker 服务可用。

```sh
docker version
docker compose version
docker info --format '{{.Architecture}}'
```

到 [发行版列表](https://github.com/xinzhizhu510/yechuan/releases) 下载对应版本的安装包和同一版本的 `SHA256SUMS`。以下以 v0.2.0 为例。

| Docker 架构      | 安装包                              |
| ---------------- | ----------------------------------- |
| x86_64 或 amd64  | `yechuan-v0.2.0-linux-amd64.tar.gz` |
| aarch64 或 arm64 | `yechuan-v0.2.0-linux-arm64.tar.gz` |

新建一个只供部署使用的空目录，把安装包和校验文件放进去。以下示例使用 Linux AMD64，ARM64 请把文件名中的 `amd64` 换成 `arm64`。确认校验显示 `OK` 后再解压。macOS 上可用 `shasum -a 256 -c` 代替 `sha256sum -c`。

```sh
file=yechuan-v0.2.0-linux-amd64.tar.gz
grep -F "  $file" SHA256SUMS | sha256sum -c -
tar -xzf "$file"
cd yechuan-v0.2.0
sh install.sh
```

安装器加载应用镜像、生成本机配置、启动数据库、执行迁移并检查服务就绪。首次安装使用独立的新项目名以避免接入已有数据卷。若是升级，请先读[备份与恢复](guide/12-backup-upgrade.md)，不要在空目录直接开启第二个实例。

## 方式二 · 源码构建

需要额外安装 Git 和 Make。镜像构建会下载 Node、Go 和前端依赖。仓库根目录运行以下命令。

```sh
git clone https://github.com/xinzhizhu510/yechuan.git
cd yechuan
make up
make setup-code
```

只在第一次建库前使用 `YECHUAN_SEED_DEMO=true make up` 可启用只读示例。正常部署无需示例。

## 创建首位管理员

1. 在安装目录运行 `sh setup-code.sh`。源码安装使用 `make setup-code`。初始化码只应由部署者读取，不要发送到群聊或公开终端记录。
2. 本机访问 [工作区](http://127.0.0.1:4180)。在远程服务器安装时，先用 SSH 端口转发连接，例如在自己的电脑运行 `ssh -N -L 8418:127.0.0.1:4180 user@your-server`，把用户名和服务器地址换成自己的，然后打开 [本机转发入口](http://127.0.0.1:8418)。
3. 输入初始化码并设置独立的管理员账号和强密码。选择注册策略。私人或小团队使用建议选择仅邀请注册。创建后，其他人无法再用初始化码创建管理员。
4. 确认能完成[第一次写作](guide/01-first-steps.md)。启用安全 Cookie 后用 HTTPS 重新登录。

## 1Panel 与 HTTPS

本节以 1Panel 管理的 OpenResty 可以访问宿主机回环端口为前提。若代理运行在独立桥接网络，先确认代理能访问应用所在网络。请保留原站、数据库及代理备份，先在独立端口验证新站。

1. 在服务器专用目录解压并按方式一安装。用 `docker compose ps -a` 确认 `db` 和 `app` 为健康状态，`migrate` 成功退出。用 `curl -fsS http://127.0.0.1:4180/readyz` 检查就绪状态。
2. 完成首次初始化。在安装目录的 `.env` 中将 `YECHUAN_SECURE_COOKIE` 设为 `true`，然后执行 `docker compose up -d --no-build --wait`。保持该文件仅部署用户可读。
3. 在 1Panel 的网站管理中选择对应域名，设置 HTTPS 证书并启用 HTTP 跳转。将根路径反向代理指向 `http://127.0.0.1:4180`，不修改请求路径。已有根路径代理时编辑原配置，避免重复添加同名 location。
4. 保留原始 Host，关闭代理缓存和响应缓冲。下方为 OpenResty 配置示例。先做配置检查再重载。不要将 MySQL 端口映射到公网。

```nginx
location / {
    proxy_pass http://127.0.0.1:4180;
    proxy_http_version 1.1;
    proxy_set_header Host $host;
    proxy_set_header Authorization $http_authorization;
    proxy_set_header X-Real-IP $remote_addr;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    proxy_set_header X-Forwarded-Proto $scheme;
    proxy_set_header Connection "";
    proxy_cache off;
    proxy_buffering off;
    proxy_read_timeout 180s;
    proxy_send_timeout 180s;
    client_max_body_size 40m;
}
```

用无痕窗口打开自己的 HTTPS 域名，确认显示登录页。测试登录、上传图片、保存草稿、退出登录后无法读取私有文档。切换旧站前检查是否还存在指向旧应用的缓存规则。

要接入 Codex，请把同一域名下的 `/mcp` 和 `/api/` 都转发到页川，保留 `Host` 和 `Authorization`，不要在日志中记录认证头或请求体。反向代理就绪后再按[外部助手接入步骤](guide/07-ai.md)开启 MCP。浏览器直接打开 `/mcp` 返回 405 属于正常情况，验证连接要用客户端发送 POST 请求。

## 日常操作

所有命令都在原部署目录执行。要更换默认端口，在 `.env` 中修改 `YECHUAN_PORT`，再运行 `docker compose up -d --no-build --wait` 并同步修改反向代理。

| 目标               | 命令                                                     |
| ------------------ | -------------------------------------------------------- |
| 确认当前项目和卷   | `docker compose ls` 和 `docker compose config --volumes` |
| 查看状态           | `docker compose ps -a`                                   |
| 排查启动问题       | `docker compose logs --tail 80 migrate app`              |
| 停止服务并保留数据 | `docker compose stop`                                    |
| 恢复服务           | `docker compose up -d --no-build --wait`                 |

不要用删除卷的方式修复启动问题。请备份数据库、配置主密钥和已启用的对象存储。升级预构建包时，在新目录解压，安全复制原 `.env` 并保留原项目名，确认数据库卷、镜像版本和回退方案，再使用 `sh install.sh`。从源码版迁移到预构建版前应单独验证项目名及卷映射。

接下来可以[导入 MrDoc](guide/08-import-export.md)、[创建团队](guide/04-spaces.md)或查阅[故障排查](guide/13-faq.md)。

[返回手册](guide/README.md) · [下一篇 · 第一次使用](guide/01-first-steps.md)
