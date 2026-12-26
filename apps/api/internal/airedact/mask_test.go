package airedact

import (
	"strings"
	"testing"
)

func TestMask(t *testing.T) {
	for _, tt := range []struct {
		name, input, want string
		count             int
	}{
		{"caps", "SK-Demo-Key-1234567 akid00000000000000 GHp_00000000000000", "***** ***** *****", 3},
		{"camel", "myPassword=a1b2 clientSecret=xyz apiKey=abc myApiKey=xyz", "myPassword=***** clientSecret=***** apiKey=***** myApiKey=*****", 4},
		{"nextLine", "密钥：\nxyz\npassword:\r\n\"plain value\"\nBearer\nabcdef\nAuthorization: Bearer\nxyzabc", "密钥：\n*****\npassword:\r\n\"*****\"\nBearer\n*****\nAuthorization: Bearer\n*****", 4},
		{"markdown", "前文 \x60API_KEY=xxx\x60，密钥：\x60xxx\x60；密钥：xxxx。后文", "前文 \x60API_KEY=*****\x60，密钥：\x60*****\x60；密钥：*****。后文", 3},
		{"style", "**密码：** abc123，**API Key**：**秘密词**；令牌是「简短 abc」", "**密码：** *****，**API Key**：*********；令牌是「*****」", 3},
		{"json", `{"apiKey":"a\"b c","password": "a:b-c", "id":"v3","token":"xyz"}`, `{"apiKey":"*****","password": "*****", "id":"v3","token":"*****"}`, 3},
		{"quote", "api_key: 'ab cd'\n密钥为“含有 空格 的值”，用于演示。", "api_key: '*****'\n密钥为“*****”，用于演示。", 2},
		{"env", "\x60\x60\x60sh\nexport FOO_API_KEY=abc+def/ghi== # 说明\nMYSQL_PASSWORD='p#a!ss abc'\nAWS_SECRET_ACCESS_KEY=xyz\n\x60\x60\x60", "\x60\x60\x60sh\nexport FOO_API_KEY=***** # 说明\nMYSQL_PASSWORD='*****'\nAWS_SECRET_ACCESS_KEY=*****\n\x60\x60\x60", 3},
		{"curl", `curl -H 'Authorization: Bearer xyzabc' --password "demo value"`, `curl -H 'Authorization: Bearer *****' --password "*****"`, 2},
		{"auth", `{"Authorization":"Bearer abcdef1234"} Authorization: Basic abcdef==`, `{"Authorization":"Bearer *****"} Authorization: Basic *****`, 2},
		{"signed", "[下载](https://example.test/a?X-Amz-Credential=FAKE%2Fdemo&X-Amz-Signature=abc123&version=2026#here)", "[下载](https://example.test/a?X-Amz-Credential=*****&X-Amz-Signature=*****&version=2026#here)", 2},
		{"cos", "https://example.test/file?q-ak=abc&q-signature=abcd&token=efghi#part", "https://example.test/file?q-ak=*****&q-signature=*****&token=*****#part", 3},
		{"userInfo", "mysql://alice:dummy%40example@db.example/docs?sslmode=disable", "mysql://alice:*****@db.example/docs?sslmode=disable", 1},
		{"tableRow", "| 字段 | 值 | 备注 |\n| --- | --- | --- |\n| API Key | \x60abc d\x60 | 保留 |\n| token | abc | 例子 |", "| 字段 | 值 | 备注 |\n| --- | --- | --- |\n| API Key | \x60*****\x60 | 保留 |\n| token | ***** | 例子 |", 2},
		{"tableColumn", "用户 | 密码 | 说明\n---|:---:|---\n甲 | abc | 保留\n乙 | \x60ab c\x60 | ok", "用户 | 密码 | 说明\n---|:---:|---\n甲 | ***** | 保留\n乙 | \x60*****\x60 | ok", 2},
		{"yaml", "token: |-\n  first\n  second\nnext: ok", "token: |-\n  *****\n  *****\nnext: ok", 1},
		{"multiline", "secret = \"ab\r\n  cd\"\r\nok", "secret = \"*****\r\n  *****\"\r\nok", 1},
		{"pem", "private_key: |\n  -----BEGIN RSA PRIVATE KEY-----\n  AAAA\n  BBBB\n  -----END RSA PRIVATE KEY-----\nversion: 1", "private_key: |\n  -----BEGIN RSA PRIVATE KEY-----\n  *****\n  *****\n  -----END RSA PRIVATE KEY-----\nversion: 1", 1},
		{"tokens", "前：sk-demo-only-123456，ghp_0000000000000，AKID00000000000000。后", "前：*****，*****，*****。后", 3},
		{"overlap", "api_key=sk-demo-only-123456; Bearer sk-demo-only-123456", "api_key=*****; Bearer *****", 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, n := Mask(tt.input)
			if got != tt.want || n != tt.count || !Sensitive(tt.input) {
				t.Fatalf("got %q (%d), want %q (%d)", got, n, tt.want, tt.count)
			}
			if second, m := Mask(got); m != 0 || second != got || Sensitive(got) {
				t.Fatalf("重复处理不应改变内容 %q (%d)", second, m)
			}
		})
	}
}

func TestUnchanged(t *testing.T) {
	for _, text := range []string{
		"-----BEGIN PRIVATE KEY-----\n`*****`\n`*****`\n-----END PRIVATE KEY-----",
		"密码是什么？密钥是一种认证信息。\nAPI Key 使用说明：请复制后妥善保存。\n密钥：请填写你的密钥\n密码：至少 8 位",
		"PWD=/tmp/work\ntoken: string\napi_key: <your-api-key>\nsecret: *****\npassword: ***\npassword: [REDACTED]",
		"token: {{ token }}\nAPI_KEY=$" + "{API_KEY}\nsecret = process.env.SECRET\npassword: YOUR_PASSWORD\npassword = null",
		"导入版本 v2.0.1，资源 ID: 1234567890abcdef。\n[附件](/api/books/123/assets/abc?version=31&id=42)",
		"https://example.test/?key=object/path&keyId=12#tokenizer",
		"普通 *强调* 与 \x60变量名\x60、API Key、权限和访问令牌。",
		"-----BEGIN PUBLIC KEY-----\nAAAA\n-----END PUBLIC KEY-----",
	} {
		if got, n := Mask(text); got != text || n != 0 || Sensitive(text) {
			t.Errorf("不应改写 %q (%d)", got, n)
		}
	}
}

func TestRange(t *testing.T) {
	const body = "甲 密钥：abcd，乙 token=xyz"
	a := strings.Index(body, "abcd")
	for _, span := range [][2]int{{a + 1, a + 4}, {a, a + 1}, {a + 1, a + 2}, {-1, 1}, {0, len(body) + 1}, {3, 2}, {1, 3}} {
		if got, n, ok := MaskRange(body, span[0], span[1]); ok || got != "" || n != 0 {
			t.Errorf("应拒绝切开或越界 %v", span)
		}
	}
	if got, n, ok := MaskRange(body, a, a+4); !ok || got != "*****" || n != 1 {
		t.Fatalf("选区外字段名未生效 %q %d %t", got, n, ok)
	}
	if got, n, ok := MaskRange(body, 0, a); !ok || got != body[:a] || n != 0 {
		t.Fatal("选区外的凭据不应计数")
	}
	const pem = "-----BEGIN PRIVATE KEY-----\nAAAA\nBBBB\n-----END PRIVATE KEY-----"
	if _, _, ok := MaskRange(pem, strings.Index(pem, "AAAA"), strings.Index(pem, "BBBB")); ok {
		t.Fatal("不允许截取 PEM 的部分载荷")
	}
	if _, _, ok := MaskRange(pem, 0, len(pem)-1); ok {
		t.Fatal("不允许截断 PEM 尾行")
	}
	if got, n, ok := MaskRange("甲\n"+pem+"\n乙", 4, len(pem)+4); !ok || n != 1 || strings.Contains(got, "AAAA") {
		t.Fatal("应允许完整的 PEM 选区")
	}
	const quoted = "token: \"line1\nline2\""
	if _, _, ok := MaskRange(quoted, 0, strings.Index(quoted, "\n")); ok {
		t.Fatal("不允许截断多行口令")
	}
}

func TestLargeRepeated(t *testing.T) {
	// 重复的不完整引号、块标记和键值对不能触发对余下全文的反复扫描。
	const row = "token:| 密钥：“abc api_key=demo "
	const size = 1 << 20
	n := size / len(row)
	text := strings.Repeat(row, n) + strings.Repeat("z", size%len(row))
	got, count := Mask(text)
	if count != n*2 || strings.Contains(got, "demo") || strings.Contains(got, "abc") {
		t.Fatalf("大段内容漏处理，替换数 %d，预期 %d", count, n*2)
	}
}

func TestMalformedPEM(t *testing.T) {
	const begin = "-----BEGIN PRIVATE KEY-----\n"
	const end = "-----END PRIVATE KEY-----\n"
	for _, body := range []string{
		"开头\n```pem\n" + begin + "不完整载荷\n```\n这是需要保留的后文",
		"只有尾部\n" + end,
		begin + "abc\n-----END RSA PRIVATE KEY-----\n",
		begin + "abc\n```\n后续文章\n" + end,
		begin + begin + "abc\n" + end,
	} {
		if got, n := Mask(body); got != body || n != 0 || !Sensitive(got) {
			t.Fatal("残缺的私钥应保留原文并阻止外发")
		}
		if got, n, ok := MaskRange(body, 0, len(body)); ok || n != 0 || got != "" {
			t.Fatal("不得返回含残缺私钥的候选")
		}
	}
	const prefix = "可安全处理的前文"
	if got, _, ok := MaskRange(prefix+"\n"+begin+"abc", 0, len(prefix)); !ok || got != prefix {
		t.Fatal("选区未触及残缺块")
	}
}
