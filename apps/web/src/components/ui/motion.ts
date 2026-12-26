// 只声明公共控件进出场。可见性、焦点恢复和卸载时机由 Reka 控制。
const fade =
  "data-[state=open]:animate-in data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:fade-in-0 ease-out";

export const popupMotion = fade + " duration-(--motion-layout)";
export const dialogMotion = fade + " duration-(--motion-page)";
export const sheetMotion = fade + " duration-(--motion-panel)";
export const menuMotion =
  "transition-[color,background-color,box-shadow] duration-(--motion-layout) ease-out";
export const tabMotion =
  "motion-safe:starting:opacity-55 motion-safe:transition-opacity motion-safe:duration-(--motion-document) ease-out";
