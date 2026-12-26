import { test } from "node:test";
import assert from "node:assert/strict";
import {
  storageChanged,
  storageErrors,
  storageForm,
  storageRequest,
  type StorageSettings,
} from "../apps/web/src/team/storage.ts";

const saved: StorageSettings = {
  driver: "cos",
  version: 3,
  source: "admin",
  bucket: "docs-1250000000",
  region: "ap-guangzhou",
  prefix: "team/docs",
  credentialsSet: true,
  hasSessionToken: true,
  locationLocked: false,
};

test("编辑配置不回显凭据，切回 MySQL 仅提交存储方式和版本", () => {
  const form = storageForm(saved);
  assert.equal(storageChanged(saved, form), false);
  assert.equal(form.secretId + form.secretKey + form.sessionToken, "");
  form.driver = "mysql";
  form.replaceCredentials = true;
  form.secretId = "test-id";
  form.secretKey = "test-key";
  form.sessionToken = "test-token";
  assert.equal(storageChanged(saved, form), true);
  assert.deepEqual(storageRequest(saved, form), {
    driver: "mysql",
    version: 3,
  });
  assert.deepEqual(storageErrors(saved, form), {});
});

test("COS 可沿用已保存的凭据，换密钥时必须成组提交，允许清空临时令牌", () => {
  const form = storageForm(saved);
  form.secretId = "hidden-id";
  assert.deepEqual(storageRequest(saved, form), {
    driver: "cos",
    version: 3,
    bucket: saved.bucket,
    region: saved.region,
    prefix: saved.prefix,
    secretId: "",
    secretKey: "",
    sessionToken: "",
  });
  assert.deepEqual(storageErrors(saved, form), {});
  form.replaceCredentials = true;
  assert.ok(storageErrors(saved, form).secretKey);
  form.secretId = "new-id";
  form.secretKey = "new-key";
  assert.equal(storageChanged(saved, form), true);
  assert.deepEqual(storageErrors(saved, form), {});
  const input = storageRequest(saved, form);
  assert.equal(input.driver, "cos");
  assert.equal(input.secretId, "new-id");
  assert.equal(input.secretKey, "new-key");
  assert.equal(input.sessionToken, "");
});

test("首次配置 COS 校验桶名、地域、目录和凭据，空前缀使用默认值", () => {
  const initial: StorageSettings = {
    ...saved,
    driver: "mysql",
    version: 0,
    bucket: "",
    region: "",
    prefix: "",
    credentialsSet: false,
    hasSessionToken: false,
    source: "environment",
  };
  const form = storageForm(initial);
  assert.equal(storageChanged(initial, form), false);
  form.driver = "cos";
  form.bucket = "not-a-bucket";
  form.region = "https://host.test";
  form.prefix = "../docs";
  assert.deepEqual(Object.keys(storageErrors(initial, form)).sort(), [
    "bucket",
    "prefix",
    "region",
    "secretId",
    "secretKey",
  ]);
  form.bucket = saved.bucket;
  form.region = saved.region;
  form.secretId = "example-id";
  form.secretKey = "example-key";
  for (const prefix of ["/team", "a//b", "a/./b", "a".repeat(385)]) {
    form.prefix = prefix;
    assert.ok(storageErrors(initial, form).prefix);
  }
  form.prefix = " ";
  form.sessionToken = "a".repeat(8193);
  assert.ok(storageErrors(initial, form).sessionToken);
  form.sessionToken = "invalid\n";
  assert.ok(storageErrors(initial, form).sessionToken);
  form.sessionToken = "test-token";
  assert.deepEqual(storageErrors(initial, form), {});
  const input = storageRequest(initial, form);
  assert.equal(input.driver, "cos");
  assert.equal(input.version, 0);
  assert.equal(input.prefix, "yechuan");
  assert.equal(input.sessionToken, "test-token");
});

test("已有 COS 对象时按服务器返回的桶和地域提交，可调整目录前缀", () => {
  const locked = { ...saved, locationLocked: true };
  const form = storageForm(locked);
  form.bucket = "changed-123";
  form.region = "ap-shanghai";
  assert.equal(storageChanged(locked, form), false);
  form.prefix = " team/new-docs ";
  assert.equal(storageChanged(locked, form), true);
  const input = storageRequest(locked, form);
  assert.equal(input.driver, "cos");
  assert.equal(input.bucket, locked.bucket);
  assert.equal(input.region, locked.region);
  assert.equal(input.prefix, "team/new-docs");
  assert.equal(
    storageChanged({ ...saved, source: "environment" }, storageForm(saved)),
    true,
  );
});
