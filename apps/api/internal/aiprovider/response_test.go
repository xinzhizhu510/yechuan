package aiprovider

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
)

func TestTruncatedOrInvalidStream(t *testing.T) {
	const (
		first = "data: {\"choices\":[{\"delta\":{\"content\":\"片段\"}}]}\n\n"
		stop  = "data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}]}\n\n"
		usage = "data: {\"choices\":[],\"usage\":{\"prompt_tokens\":2,\"completion_tokens\":3}}\n\n"
		done  = "data: [DONE]\n\n"
	)
	for name, data := range map[string]string{
		"missingDone":    first + stop + usage,
		"missingStop":    first + done,
		"earlyEOF":       first + stop + "data: [DONE]",
		"truncatedJSON":  first + "data: {\"choices\":\n\n" + stop + done,
		"errorEvent":     first + "event: error\ndata: private\n\n" + stop + done,
		"errorBody":      first + "data: {\"error\":{\"message\":\"private\"}}\n\n" + stop + done,
		"twoCompletions": first + stop + first + done,
		"length":         first + strings.ReplaceAll(stop, "stop", "length") + done,
		"filtered":       first + strings.ReplaceAll(stop, "stop", "content_filter") + done,
		"secret":         strings.ReplaceAll(first, "片段", "sk-sam") + strings.ReplaceAll(first, "片段", "ple-only") + stop + done,
	} {
		t.Run(name, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "text/event-stream")
				io.WriteString(w, data)
			})
			var preview strings.Builder
			got, err := c.Complete(t.Context(), testConfig, Request{}, func(text string) error { preview.WriteString(text); return nil })
			if got.Text != "" || (name == "secret" && preview.Len() != 0) {
				t.Fatal("不完整或异常流不应返回可用结果或回显密钥")
			}
			if name == "missingDone" && got.Usage != (Usage{2, 3, true}) {
				t.Error("保留失败请求已返回的用量")
			}
			if name == "length" {
				assertCode(t, err, "ai_incomplete")
			} else {
				assertCode(t, err, "invalid_ai_response")
			}
		})
	}
}

func TestJSONWithCallbackAndNoUsage(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"choices":[{"message":{"content":"写作s"},"finish_reason":"stop"}]}`)
	})
	var preview strings.Builder
	got, err := c.Complete(t.Context(), testConfig, Request{}, func(s string) error { preview.WriteString(s); return nil })
	if err != nil || got.Text != "写作s" || preview.String() != got.Text || got.Usage.Known {
		t.Fatalf("兼容 JSON 回复异常 %+v %v", got, err)
	}
}

func TestInvalidJSONResponse(t *testing.T) {
	for name, data := range map[string]string{
		"errorBody": `{"error":{"message":"private"}}`,
		"trailing":  jsonAnswer + "{}",
		"negative":  strings.Replace(jsonAnswer, ":3", ":-1", 1),
		"blank":     strings.Replace(jsonAnswer, "OK", " ", 1),
		"noStop":    strings.Replace(jsonAnswer, "stop", "", 1),
		"secret":    strings.Replace(jsonAnswer, "OK", testConfig.APIKey, 1),
		"size":      strings.Replace(jsonAnswer, "OK", strings.Repeat("x", maxTextBytes+1), 1),
	} {
		t.Run(name, func(t *testing.T) {
			c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				io.WriteString(w, data)
			})
			_, err := Test(t.Context(), c, testConfig)
			if name == "size" {
				assertCode(t, err, "ai_response_too_large")
			} else {
				assertCode(t, err, "invalid_ai_response")
			}
		})
	}
}

func TestResponseByteLimit(t *testing.T) {
	c := fixture(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Content-Length", strconv.Itoa(maxResponseBytes+1))
		io.WriteString(w, jsonAnswer)
	})
	_, err := Test(t.Context(), c, testConfig)
	assertCode(t, err, "ai_response_too_large")
}
