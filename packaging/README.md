# 页川预构建版

安装前请确认来自页川官方仓库，并核对同一发行版的 SHA256SUMS。首次安装请在独立目录执行 `sh install.sh`。应用镜像在压缩包内，MySQL 8.4.8 首次运行时由 Docker 获取。

启动后在本机打开 http://127.0.0.1:4180 ，运行 `sh setup-code.sh` 查看初始化码。若使用远程服务器，请参考 [安装与 HTTPS](https://github.com/xinzhizhu510/yechuan/blob/main/docs/install.md)。请勿公开初始化码、配置文件或原始数据库。

升级前请备份数据库、密钥和附件。在新目录保留原部署的 .env 和 COMPOSE_PROJECT_NAME，再运行安装脚本。不要将程序更新当作一次空库安装。

[图文手册](https://github.com/xinzhizhu510/yechuan/tree/main/docs/guide) · [版本说明与问题反馈](https://github.com/xinzhizhu510/yechuan)
