import { get, getDownload, postForm, type Download } from "@/api";
import { fileName } from "@/share/guest/model";
import { importData, type Preview, type Report, type Scope } from "./model";

const path = (bookId: string) => "/books/" + bookId;
export const transferApi = {
  preview: (file: File, signal: AbortSignal) =>
    postForm<Preview>("/imports/preview", importData(file), signal),
  confirm: (file: File, token: string, name: string, signal: AbortSignal) =>
    postForm<Report>(
      "/imports/confirm",
      importData(file, { token, name }),
      signal,
    ),
  report: (id: string, signal: AbortSignal) =>
    get<{ report: Report | null }>(path(id) + "/import", signal),
  source: (id: string, signal: AbortSignal) =>
    getDownload(path(id) + "/import/source", signal),
  bundle: (id: string, scope: Scope, signal: AbortSignal) =>
    getDownload(path(id) + "/export?scope=" + scope, signal),
};

export function saveFile({ blob, disposition }: Download, fallback: string) {
  const link = document.createElement("a");
  link.href = URL.createObjectURL(blob);
  link.download = fileName(disposition, fallback);
  link.click();
  setTimeout(() => URL.revokeObjectURL(link.href), 1000);
}

export function saveReport(report: Report) {
  const blob = new Blob([JSON.stringify(report, null, 2)], {
    type: "application/json;charset=utf-8",
  });
  saveFile({ blob, disposition: "" }, report.name + "-迁移报告.json");
}
