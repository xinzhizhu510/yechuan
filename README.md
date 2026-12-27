<p align="center"><img src="apps/web/public/yechuan.svg" width="66" alt="页川标志"></p>

<h1 align="center">页川 · YeChuan</h1>

<p align="center">汇万千文字，成知识之川。</p>

<p align="center">
  <a href="https://doc.xinzhizhu510.cn/#share/d19e8cf43165b5889cd9f40068a469410509272fe79bbdaa7d4be15eca1d958a">在线使用手册</a> ·
  <a href="docs/install.md">安装与部署</a> ·
  <a href="docs/guide/08-import-export.md">从 MrDoc 迁移</a> ·
  <a href="https://github.com/xinzhizhu510/yechuan/releases">下载发行版</a>
</p>

页川是可以部署在自己服务器上的 Markdown 知识库。用同一个账号写个人笔记、加入多个团队，与同事一起修改草稿。审核通过后，阅读者看到的是提交时的版本，后续修改仍留在草稿里。

![页川编辑器中的发布流程示例](docs/guide/images/editor.png)

## 从一篇文档开始

| 你想做的事              | 页川怎么帮你                                                                                                                   |
| ----------------------- | ------------------------------------------------------------------------------------------------------------------------------ |
| 把旧文档带过来          | [导入 MrDoc 或 Markdown ZIP](docs/guide/08-import-export.md)，先看目录、重名和缺失附件，再决定是否导入。                       |
| 一边写一边核对版式      | 在[编辑器](docs/guide/03-editor.md)里切换源码、分屏和阅读预览。历史版本可以恢复成草稿。                                        |
| 与同事一起维护手册      | 按[文集分配角色](docs/guide/02-books.md)，在原文旁[讨论具体段落](docs/guide/09-comments.md)，解决后仍可重新打开。              |
| 把散落的信息找出来      | 用[拼音、模糊搜索和智能文件夹](docs/guide/05-search.md)定位内容。跨文集替换前逐篇核对差异。                                    |
| 让 AI 帮忙整理          | [本地排版](docs/guide/07-ai.md)无需密钥。可选接入兼容 Chat Completions 的模型，核对发送内容与修改差异后再采纳。                |
| 在 Codex 中记录排障过程 | 通过[外部助手接入](docs/api/external-assistants.md)授权目录和操作，使用 MCP 或开放 API 保存草稿，在页川核对修改和发布。        |
| 控制资料去向            | [分享](docs/guide/06-sharing.md)可固定发布版本。附件默认保存在 MySQL，也可以[迁移到私有腾讯云 COS](docs/guide/10-storage.md)。 |

## 用 Codex 记录刚解决的问题

从 [v0.2.0](CHANGELOG.md) 起，页川可以接收 Codex 整理的排障记录。无需为页川配置模型密钥。

1. 管理员在「外部助手管理」开启 MCP。用户在「外部助手接入」为当前设备选择一本文集或一个目录。
2. 自定义权限，只勾选「搜索文档」和「创建草稿」，即可按标题查重并保存新文章。按[接入指南](docs/guide/07-ai.md)设置令牌，先验证默认位置。
3. 对 Codex 说「把刚才的问题整理成页川草稿，写清现象、原因、解决步骤和验证结果」。打开返回的文档链接核对草稿，确认后再发布。

[配置与工具清单](docs/api/external-assistants.md) · [可选的页川写作技能](integrations/codex/yechuan/SKILL.md) · [连接排错](docs/guide/13-faq.md)

## 快速启动

已有 Docker 和 Compose 插件时，可从 [Releases](https://github.com/xinzhizhu510/yechuan/releases) 下载对应 CPU 架构的预构建包，解压后运行 `sh install.sh`。首次启动需要获取 MySQL 8.4.8 镜像。完整步骤见 [Docker 和 1Panel 安装](docs/install.md)。

也可以用 Git、Make、OpenSSL 和 Docker 从源码启动。

```sh
git clone https://github.com/xinzhizhu510/yechuan.git
cd yechuan
make up
make setup-code
```

打开 [本机工作区](http://127.0.0.1:4180)，输入终端显示的初始化码，自己设置首位管理员的账号和密码。没有通用默认密码。第一次使用建议先[创建私人文集，发布一篇文档](docs/guide/01-first-steps.md)。

## 使用手册

无需登录即可[阅读在线手册](https://doc.xinzhizhu510.cn/#share/d19e8cf43165b5889cd9f40068a469410509272fe79bbdaa7d4be15eca1d958a)，查看最新发布的内容。也可以在 GitHub 上[查阅 Markdown 原文](docs/guide/README.md)，或下载发行版中的 `yechuan-guide.html` 离线查看。

想把手册导入自己的页川？下载发行版中的 `yechuan-guide.zip`，在工作台右上角点击「导入」，预览后确认。导入的文章是私有草稿，你可以按团队需要修改。

## 参与开发

前端使用 Vue 3、TypeScript、shadcn-vue 和 Vite。后端使用 Go、Gin 和 GORM。生产镜像由 Go 服务提供同源页面与接口，数据库使用 MySQL 8.4。

- [贡献指南](CONTRIBUTING.md) · [开发与功能参考](docs/reference.md) · [接口索引](docs/frontend-api.md)
- [备份和升级](docs/guide/12-backup-upgrade.md) · [常见问题](docs/guide/13-faq.md) · [安全问题反馈](SECURITY.md)
- [版本记录](CHANGELOG.md) · [Apache-2.0](LICENSE) · [第三方许可](THIRD_PARTY_NOTICES.txt)
