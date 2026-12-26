import { toast as sonner } from "vue-sonner";

// 相同类型和文案复用同一条提示。持续失败的轮询由请求方只在进入失败状态时通知。
export const toast = {
  success(text: string) {
    sonner.success(text, { id: "success:" + text, duration: 3000 });
  },
  error(text: string) {
    sonner.error(text, { id: "error:" + text, duration: 5000 });
  },
  clear() {
    sonner.dismiss();
  },
};
