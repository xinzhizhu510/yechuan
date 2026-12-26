// 根据打开的任务选一次尺寸。可用高度由 DialogLayout 统一限制，
// 切换标签、步骤和异步结果时只替换内容，不改变居中弹窗的边界。
export const dialogSizes = {
  auto: "",
  compact: "h-[23rem] sm:max-w-lg",
  form: "h-[30rem] sm:max-w-lg",
  panel: "h-[36rem] sm:max-w-2xl",
  settings: "h-[40rem] sm:max-w-3xl",
  workspace: "h-[44rem] sm:max-w-5xl",
};
export type DialogSize = keyof typeof dialogSizes;
