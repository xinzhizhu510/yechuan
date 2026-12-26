import { pack } from "./zip.mjs";

export const collection = "团队入职手册";
export const logo = Buffer.from(
  "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mP8/x8AAwMCAO+n3S0AAAAASUVORK5CYII=",
  "base64",
);
export const list = Buffer.from("账号申请，设备领取，会议安排 🌿");
const yaml = `project_name: 团队入职手册
project_desc: 新同事第一周的工作指南
project_role: 0
toc:
- children:
  - children: []
    editor_mode: 1
    file: 第一天-102.md
    id: 102
    name: 第一天
    parent_doc: 101
  - children: []
    editor_mode: 2
    file: 开发环境-103.md
    id: 103
    name: 开发环境
    parent_doc: 101
  editor_mode: 1
  file: 入职指南-101.md
  id: 101
  name: 入职指南
  parent_doc: 0
- children: []
  editor_mode: 1
  file: 常用工具-110.md
  id: 110
  name: 常用工具
  parent_doc: 0
- children: []
  editor_mode: 1
  file: 常用工具-111.md
  id: 111
  name: 常用工具
  parent_doc: 0
`;
export function sampleBundle(extra = []) {
  return pack([
    ["mrdoc.yaml", yaml],
    [
      "入职指南-101.md",
      "欢迎加入团队 🌿\n\n请先阅读[第一天](/doc/102/)，再配置[开发环境](开发环境-103.md)。\n\n![标志](./media/pic/logo.png)\n\n[入职清单](/media/files/入职%20清单.txt)",
    ],
    [
      "第一天-102.md",
      "## 领取设备\n\n请联系行政同事领取电脑。\n\n[返回指南](/project/5/doc/101/)",
    ],
    [
      "开发环境-103.md",
      "## 配置开发环境\n\n安装 Git 和 Docker。\n\n![设备截图](./media/pic/设备截图.png)",
    ],
    ["常用工具-110.md", "## 日常沟通\n\n查阅团队日历。"],
    ["常用工具-111.md", "## 开发工具\n\n配置编辑器和终端。"],
    ["media/pic/logo.png", logo],
    ["media/files/入职 清单.txt", list],
    ...extra,
  ]);
}
