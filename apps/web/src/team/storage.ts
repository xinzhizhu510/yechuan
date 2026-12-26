export type StorageDriver = "mysql" | "cos";
export const driverNames = { mysql: "MySQL", cos: "腾讯云 COS" };

interface Location {
  bucket: string;
  region: string;
  prefix: string;
}

interface Credentials {
  secretId: string;
  secretKey: string;
  sessionToken: string;
}

export interface StorageSettings extends Location {
  driver: StorageDriver;
  version: number;
  credentialsSet: boolean;
  hasSessionToken: boolean;
  locationLocked: boolean;
  source: "environment" | "admin";
}

export interface StorageForm extends Location, Credentials {
  driver: StorageDriver;
  replaceCredentials: boolean;
}

export type StorageRequest =
  | { driver: "mysql"; version: number }
  | ({ driver: "cos"; version: number } & Location & Credentials);

export type StorageErrors = Partial<
  Record<keyof (Location & Credentials), string>
>;

export function emptyCredentials(): Credentials {
  return { secretId: "", secretKey: "", sessionToken: "" };
}

export function storageForm(saved?: StorageSettings): StorageForm {
  return {
    driver: saved?.driver ?? "mysql",
    bucket: saved?.bucket ?? "",
    region: saved?.region ?? "",
    prefix: saved?.prefix || "yechuan",
    replaceCredentials: false,
    ...emptyCredentials(),
  };
}

// 切换到 MySQL 时不发送草稿中的 COS 字段。沿用已保存凭据时也不提交隐藏输入。
export function storageRequest(
  saved: StorageSettings,
  form: StorageForm,
): StorageRequest {
  const { version } = saved;
  if (form.driver === "mysql") return { driver: "mysql", version };
  const { secretId, secretKey, sessionToken } = form;
  return {
    driver: "cos",
    version,
    bucket: saved.locationLocked ? saved.bucket : form.bucket.trim(),
    region: saved.locationLocked ? saved.region : form.region.trim(),
    prefix: form.prefix.trim() || "yechuan",
    ...(saved.credentialsSet && !form.replaceCredentials
      ? emptyCredentials()
      : { secretId, secretKey, sessionToken }),
  };
}

// 服务器环境已启用 COS 时，也允许直接保存到后台，今后由管理员维护。
export function storageChanged(saved: StorageSettings, form: StorageForm) {
  const input = storageRequest(saved, form);
  if (saved.driver !== input.driver) return true;
  if (input.driver === "mysql") return false;
  return (
    saved.source === "environment" ||
    !saved.credentialsSet ||
    form.replaceCredentials ||
    input.bucket !== saved.bucket ||
    input.region !== saved.region ||
    input.prefix.replace(/\/$/, "") !== saved.prefix
  );
}

export function storageErrors(
  saved: StorageSettings,
  form: StorageForm,
): StorageErrors {
  const input = storageRequest(saved, form);
  if (input.driver === "mysql") return {};
  const errors: StorageErrors = {};
  if (
    !/^[a-z0-9]([a-z0-9-]*[a-z0-9])?-[0-9]+$/.test(input.bucket) ||
    input.bucket.length > 63
  )
    errors.bucket = "请填写含数字 APPID 的完整桶名。";
  if (!/^[a-z]{2}(-[a-z0-9]+)+$/.test(input.region) || input.region.length > 63)
    errors.region = "请输入地域代码，例如 ap-guangzhou。";
  if (input.prefix.replace(/\/$/, "").length > 384)
    errors.prefix = "目录前缀不能超过 384 个字符。";
  else if (!/^[A-Za-z0-9_-]+(\/[A-Za-z0-9_-]+)*\/?$/.test(input.prefix))
    errors.prefix =
      "请用字母、数字、下划线或连字符命名目录，用 / 分隔各级目录。";
  if (!saved.credentialsSet || form.replaceCredentials) {
    for (const key of ["secretId", "secretKey", "sessionToken"] as const) {
      const value = input[key];
      if (!value && key !== "sessionToken")
        errors[key] =
          key === "secretId" ? "请输入 SecretId。" : "请输入 SecretKey。";
      else if (value.length > (key === "sessionToken" ? 8192 : 256))
        errors[key] =
          key === "sessionToken"
            ? "临时令牌不能超过 8192 个字符。"
            : "密钥不能超过 256 个字符。";
      else if (value && !/^[!-~]+$/.test(value))
        errors[key] = "请检查是否包含空格、换行或非英文字符。";
    }
  }
  return errors;
}
