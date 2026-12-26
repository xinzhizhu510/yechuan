package aiprovider

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"strings"
	"unicode/utf8"

	"yechuan/internal/core"
)

const maxTextBytes = 1 << 20

type responseFrame struct {
	Error   *json.RawMessage `json:"error"`
	Choices []struct {
		Index        int      `json:"index"`
		Message      *message `json:"message"`
		Delta        *message `json:"delta"`
		FinishReason string   `json:"finish_reason"`
	} `json:"choices"`
	Usage *struct {
		Input  *int `json:"prompt_tokens"`
		Output *int `json:"completion_tokens"`
	} `json:"usage"`
}

type completion struct {
	ctx     context.Context
	emit    func(string) error
	secret  string
	text    strings.Builder
	sent    int
	stopped bool
	usage   Usage
}

func invalidResponse() error {
	return core.Error(502, "invalid_ai_response", "模型服务没有返回完整有效的文字结果")
}

func tooLarge() error {
	return core.Error(502, "ai_response_too_large", "模型回复过长，请缩小生成范围")
}

func (c *completion) accept(data []byte, stream bool) error {
	var frame responseFrame
	if !utf8.Valid(data) || json.Unmarshal(data, &frame) != nil || frame.Error != nil {
		return invalidResponse()
	}
	if u := frame.Usage; u != nil && u.Input != nil && u.Output != nil {
		if *u.Input < 0 || *u.Output < 0 || *u.Input > 1<<31-1 || *u.Output > 1<<31-1 {
			return invalidResponse()
		}
		c.usage = Usage{InputTokens: *u.Input, OutputTokens: *u.Output, Known: true}
	}
	// 标准流会在 stop 后、[DONE] 前单独发送用量。
	if stream && c.stopped && len(frame.Choices) == 0 && frame.Usage != nil {
		return nil
	}
	if c.stopped || len(frame.Choices) != 1 || frame.Choices[0].Index != 0 {
		return invalidResponse()
	}
	choice := frame.Choices[0]
	switch choice.FinishReason {
	case "stop":
		c.stopped = true
	case "":
		if !stream {
			return invalidResponse()
		}
	case "length":
		return core.Error(502, "ai_incomplete", "模型输出达到长度上限，请缩小生成范围")
	default:
		return invalidResponse()
	}
	part := choice.Message
	if stream {
		if choice.Message != nil {
			return invalidResponse()
		}
		part = choice.Delta
	}
	if part == nil {
		if stream && c.stopped {
			return nil
		}
		return invalidResponse()
	}
	if len(part.Content) > maxTextBytes-c.text.Len() {
		return tooLarge()
	}
	c.text.WriteString(part.Content)
	if !stream {
		return nil
	}
	return c.preview(false)
}

// 上游异常回显凭据时，跨分片的密钥前缀也要暂缓发送。
func (c *completion) preview(final bool) error {
	pending := c.text.String()[c.sent:]
	if strings.Contains(pending, c.secret) {
		return invalidResponse()
	}
	if !final {
		for n := min(len(c.secret)-1, len(pending)); n > 0; n-- {
			if strings.HasSuffix(pending, c.secret[:n]) {
				pending = pending[:len(pending)-n]
				break
			}
		}
	}
	if pending != "" && c.emit != nil {
		if c.ctx.Err() != nil {
			return transportError(c.ctx, c.ctx.Err())
		}
		if err := c.emit(pending); err != nil {
			return err
		}
	}
	c.sent += len(pending)
	return nil
}

// SSE 允许 LF、CRLF 和单独的 CR。分片恰好在 CR 处切开时等下一个字节再判断。
func splitLine(data []byte, eof bool) (int, []byte, error) {
	if i := bytes.IndexAny(data, "\r\n"); i >= 0 {
		n := i + 1
		if data[i] == '\r' {
			if n == len(data) && !eof {
				return 0, nil, nil
			}
			if n < len(data) && data[n] == '\n' {
				n++
			}
		}
		return n, data[:i], nil
	}
	if eof && len(data) > 0 {
		return len(data), data, nil
	}
	return 0, nil, nil
}

func (c *completion) readStream(r io.Reader) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(nil, maxResponseBytes)
	scanner.Split(splitLine)
	first := true
	var event strings.Builder
	for scanner.Scan() {
		if c.ctx.Err() != nil {
			return transportError(c.ctx, c.ctx.Err())
		}
		line := scanner.Text()
		if first {
			line = strings.TrimPrefix(line, "\ufeff")
			first = false
		}
		if line == "" {
			if event.Len() == 0 {
				continue
			}
			data := strings.TrimSuffix(event.String(), "\n")
			event.Reset()
			if data == "[DONE]" {
				if !c.stopped {
					return invalidResponse()
				}
				return nil
			}
			if err := c.accept([]byte(data), true); err != nil {
				return err
			}
			continue
		}
		field, value, _ := strings.Cut(line, ":")
		value = strings.TrimPrefix(value, " ")
		switch field {
		case "event":
			if value == "error" {
				return invalidResponse()
			}
		case "data":
			event.WriteString(value)
			event.WriteByte('\n')
		}
	}
	if err := scanner.Err(); err != nil {
		return transportError(c.ctx, err)
	}
	// EOF 即便发生在 stop 之后也可能是网络截断，不能将缓冲中的预览作为候选交付。
	return invalidResponse()
}
