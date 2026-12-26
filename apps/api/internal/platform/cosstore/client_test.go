package cosstore

import (
	"bytes"
	"context"
	"errors"
	"hash/crc64"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

const (
	bucket = "test-docs-1250000000"
	region = "ap-guangzhou"
	object = "yechuan/assets/123"
)

type mockTransport func(*http.Request) (*http.Response, error)

func (f mockTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func testClient(t *testing.T, transport mockTransport) *Client {
	t.Helper()
	client, err := newClient(bucket, region, "fake-id", "fake-key", "fake-token", transport)
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestConfig(t *testing.T) {
	if _, err := New(bucket, region, "fake-id", "fake-key", ""); err != nil {
		t.Fatal(err)
	}
	for i, cfg := range [][5]string{
		{"docs", region, "id", "key", ""},
		{"a--123", region, "id", "key", ""},
		{"a.example-1", region, "id", "key", ""},
		{"docs-123@host", region, "id", "key", ""},
		{bucket, "", "id", "key", ""},
		{bucket, "ap-guangzhou.evil/", "id", "key", ""},
		{bucket, "ap-demo:443", "id", "key", ""},
		{bucket, region, "", "key", ""},
		{bucket, region, "id", "", ""},
		{bucket, region, "id", "secret value", ""},
		{bucket, region, "id", "key", "secret\r\n"},
	} {
		if _, err := New(cfg[0], cfg[1], cfg[2], cfg[3], cfg[4]); err == nil || strings.Contains(err.Error(), "secret") {
			t.Fatalf("第 %d 组无效配置未拦截或泄露凭据", i)
		}
	}
}

func TestSignedObjectOperations(t *testing.T) {
	data := []byte("页川\x00\xff")
	var methods []string
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		methods = append(methods, r.Method)
		if r.URL.Scheme != "https" || r.URL.Host != "test-docs-1250000000.cos.ap-guangzhou.myqcloud.com" ||
			r.URL.Path != "/"+object || r.URL.RawQuery != "" {
			t.Fatal("对象请求未使用预期的 HTTPS 桶地址")
		}
		if !strings.Contains(r.Header.Get("Authorization"), "q-signature=") || r.Header.Get("X-Cos-Security-Token") != "fake-token" {
			t.Fatal("缺少 COS 签名或临时凭据")
		}
		w := httptest.NewRecorder()
		switch r.Method {
		case http.MethodPut:
			body, err := io.ReadAll(r.Body)
			r.Body.Close()
			if err != nil || !bytes.Equal(body, data) || r.ContentLength != int64(len(data)) || r.Header.Get("Content-Type") != "application/octet-stream" {
				t.Fatal("上传的文件内容、长度或类型错误")
			}
			sum := crc64.Checksum(body, crc64.MakeTable(crc64.ECMA))
			w.Header().Set("X-Cos-Hash-Crc64ecma", strconv.FormatUint(sum, 10))
		case http.MethodGet:
			w.Header().Set("Content-Length", strconv.Itoa(len(data)))
			_, _ = w.Write(data)
		case http.MethodDelete:
			w.WriteHeader(http.StatusNoContent)
		}
		return w.Result(), nil
	})
	if err := c.Put(t.Context(), object, data); err != nil {
		t.Fatal(err)
	}
	got, err := c.Get(t.Context(), object, int64(len(data)))
	if err != nil || !bytes.Equal(data, got) {
		t.Fatalf("下载内容错误，%v", err)
	}
	if err := c.Remove(t.Context(), object); err != nil {
		t.Fatal(err)
	}
	if strings.Join(methods, ",") != "PUT,GET,DELETE" {
		t.Fatal("对象请求顺序或次数错误")
	}
}

func TestInvalidObjectsStayLocal(t *testing.T) {
	c := testClient(t, func(*http.Request) (*http.Response, error) {
		t.Fatal("无效对象触发网络请求")
		return nil, nil
	})
	for _, key := range []string{"", ".", "/root", "a//b", "a/../b", "a\\b", "a\x00b", strings.Repeat("a", 1025)} {
		_, getErr := c.Get(t.Context(), key, 1)
		if getErr == nil || c.Put(t.Context(), key, []byte("a")) == nil || c.Remove(t.Context(), key) == nil {
			t.Fatal("无效对象路径未被拒绝")
		}
	}
	for _, size := range []int64{-1, maxObjectSize + 1} {
		if _, err := c.Get(t.Context(), object, size); err == nil {
			t.Fatal("无效大小未被拒绝")
		}
	}
}

func TestBadChecksumsAndSizes(t *testing.T) {
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		_, _ = io.Copy(io.Discard, r.Body)
		r.Body.Close()
		w := httptest.NewRecorder()
		w.Header().Set("X-Cos-Hash-Crc64ecma", "1")
		return w.Result(), nil
	})
	if err := c.Put(t.Context(), object, []byte("abc")); err != errRequest {
		t.Fatal("上传 CRC 校验失败应返回通用错误")
	}
	for _, tc := range []struct {
		body, length string
		consumed     int
	}{
		{"a", "", 1},
		{"abcdef", "", 4},
		{"abcdef", "6", 0},
	} {
		reader := strings.NewReader(tc.body)
		c = testClient(t, func(*http.Request) (*http.Response, error) {
			w := httptest.NewRecorder()
			w.Header().Set("Content-Length", tc.length)
			resp := w.Result()
			resp.Body = io.NopCloser(reader)
			return resp, nil
		})
		if data, err := c.Get(t.Context(), object, 3); err == nil || data != nil || len(tc.body)-reader.Len() != tc.consumed {
			t.Fatal("下载长度异常时未按限额停止读取")
		}
	}
}

func TestRejectRedirectAndHTTPFailures(t *testing.T) {
	for _, status := range []int{302, 403, 404, 503} {
		calls := 0
		c := testClient(t, func(r *http.Request) (*http.Response, error) {
			calls++
			w := httptest.NewRecorder()
			w.Header().Set("Location", "https://other.example")
			w.WriteHeader(status)
			_, _ = w.WriteString("<Error><Message>private</Message></Error>")
			return w.Result(), nil
		})
		if _, err := c.Get(t.Context(), object, 3); err != errRequest || calls != 1 {
			t.Fatalf("状态码 %d 未被正确拦截或发生额外请求", status)
		}
	}
}

func TestCancellationAndTransportFailure(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	c := testClient(t, func(r *http.Request) (*http.Response, error) {
		cancel()
		return nil, r.Context().Err()
	})
	if _, err := c.Get(ctx, object, 3); !errors.Is(err, context.Canceled) {
		t.Fatal("取消信号未传递")
	}
	c = testClient(t, func(r *http.Request) (*http.Response, error) {
		return nil, errors.New("private details")
	})
	if err := c.Remove(t.Context(), object); err != errRequest {
		t.Fatal("网络错误未脱敏")
	}
}
