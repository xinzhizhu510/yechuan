package main

import (
	"strings"
	"testing"
)

func resetStorage(t *testing.T) {
	t.Helper()
	t.Setenv("YECHUAN_STORAGE_DRIVER", "")
	for _, name := range []string{"BUCKET", "REGION", "PREFIX", "SECRET_ID", "SECRET_KEY", "SESSION_TOKEN"} {
		t.Setenv("YECHUAN_COS_"+name, "")
	}
}

func mockConfig(t *testing.T) {
	t.Helper()
	resetStorage(t)
	t.Setenv("YECHUAN_STORAGE_DRIVER", "cos")
	t.Setenv("YECHUAN_COS_BUCKET", "test-docs-1250000000")
	t.Setenv("YECHUAN_COS_REGION", "ap-guangzhou")
	t.Setenv("YECHUAN_COS_SECRET_ID", "mock-id")
	t.Setenv("YECHUAN_COS_SECRET_KEY", "mock-key")
	t.Setenv("YECHUAN_COS_SESSION_TOKEN", "mock-token")
}

func TestFileStorage(t *testing.T) {
	resetStorage(t)
	if _, err := fileStorage(); err != nil {
		t.Fatal(err)
	}
	for _, mode := range []string{"oss", "cos", "other"} {
		t.Setenv("YECHUAN_STORAGE_DRIVER", mode)
		if _, err := fileStorage(); err == nil {
			t.Fatal("错误模式或缺少 COS 配置未被拒绝")
		}
	}
	mockConfig(t)
	for _, mode := range []string{"cos", "mysql"} {
		t.Setenv("YECHUAN_STORAGE_DRIVER", mode)
		if _, err := fileStorage(); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"BUCKET", "REGION", "SECRET_ID", "SECRET_KEY"} {
		mockConfig(t)
		t.Setenv("YECHUAN_COS_"+name, "")
		if _, err := fileStorage(); err == nil || strings.Contains(err.Error(), "mock-") {
			t.Fatal("未能安全拦截配置缺失", name)
		}
	}
	mockConfig(t)
	t.Setenv("YECHUAN_COS_SESSION_TOKEN", "")
	for _, prefix := range []string{"team/yechuan/", "test_APP-1", ""} {
		t.Setenv("YECHUAN_COS_PREFIX", prefix)
		if _, err := fileStorage(); err != nil {
			t.Fatal(err)
		}
	}
	for _, prefix := range []string{"/", "/test", "a/../b", "a//b", "a b", "a?b", strings.Repeat("a", 385)} {
		t.Setenv("YECHUAN_COS_PREFIX", prefix)
		if _, err := fileStorage(); err == nil {
			t.Fatal("未拒绝不安全的前缀")
		}
	}
}
