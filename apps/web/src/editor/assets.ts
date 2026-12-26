import { post } from "@/api";
import { reference } from "./reference";
export async function uploadAsset(
  path: string,
  file: File,
  signal: AbortSignal,
) {
  if (file.size === 0 || file.size > 5 * 1024 * 1024)
    throw new Error("请上传非空且不超过 5 MiB 的文件。");
  const data = await new Promise<string>((resolve, reject) => {
    const reader = new FileReader();
    reader.onload = () => resolve(String(reader.result).split(",")[1]);
    reader.onerror = () => reject(new Error("无法读取文件，请重新选择。"));
    reader.readAsDataURL(file);
  });
  signal.throwIfAborted();
  const asset = await post<{ url: string; name: string; image: boolean }>(
    path + "/assets",
    { data, name: file.name },
    signal,
  );
  return reference(asset.name, asset.url, asset.image);
}
