// 站点只允许同源图片。小尺寸 SVG 也要单独打包，避免被构建工具内联成 data: 地址。
import mint from "./portraits/portrait-01.svg?no-inline";
import blue from "./portraits/portrait-02.svg?no-inline";
import lilac from "./portraits/portrait-03.svg?no-inline";
import amber from "./portraits/portrait-04.svg?no-inline";
import coral from "./portraits/portrait-05.svg?no-inline";
import sage from "./portraits/portrait-06.svg?no-inline";
import silver from "./portraits/portrait-07.svg?no-inline";
import apricot from "./portraits/portrait-08.svg?no-inline";

export const avatarOptions = [
  { id: "", label: "默认头像", src: "" },
  { id: "portrait-01", label: "松绿短发", src: mint },
  { id: "portrait-02", label: "湖蓝圆镜", src: blue },
  { id: "portrait-03", label: "藤紫发髻", src: lilac },
  { id: "portrait-04", label: "暖橙卷发", src: amber },
  { id: "portrait-05", label: "珊瑚发带", src: coral },
  { id: "portrait-06", label: "青绿短须", src: sage },
  { id: "portrait-07", label: "银发眼镜", src: silver },
  { id: "portrait-08", label: "杏色棒球帽", src: apricot },
] as const;

export type AvatarId = (typeof avatarOptions)[number]["id"];

// 服务端返回的是预设编号，未知值不能直接作为图片地址或文字展示。
export function avatarFor(id: string) {
  return avatarOptions.find((item) => item.id === id) ?? avatarOptions[0];
}
