import type { ScrollAnchor } from "./scrollAnchor";

export const modes = {
  live: "即时渲染",
  source: "源码",
  split: "分屏",
  preview: "阅读预览",
} as const;
export type Mode = keyof typeof modes;
export type Position = {
  source: boolean;
  readingTop: number;
  viewportAnchor?: ScrollAnchor;
  anchor: number;
  head: number;
  top: number;
  previewTop: number;
  mode: Mode;
  lastEdit: Exclude<Mode, "preview">;
};
export function newPosition(): Position {
  return {
    source: false,
    readingTop: 0,
    anchor: 0,
    head: 0,
    top: 0,
    previewTop: 0,
    mode: "live",
    lastEdit: "live",
  };
}
