package connector

import (
	"bytes"
	"encoding/json"
	"net"
	"net/url"
	"slices"
	"strings"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/storage"
)

// 客户端只使用独立 Bearer 凭据，不接受浏览器会话或从查询串传令牌。
func externalCall(c *gin.Context, open bool) (invocation, error) {
	call := invocation{open: open, rid: c.Writer.Header().Get("X-Request-Id")}
	r := c.Request
	if origin := r.Header.Get("Origin"); origin != "" {
		source, err := url.Parse(origin)
		if err != nil || source.Host != r.Host || source.User != nil || (source.Scheme != "https" && source.Scheme != "http") {
			return call, core.Error(403, "origin", "请求来源不匹配")
		}
	}
	values := r.Header.Values("Authorization")
	if len(values) == 1 {
		auth := strings.Fields(values[0])
		if len(auth) == 2 && strings.EqualFold(auth[0], "Bearer") {
			call.token = auth[1]
		}
	}
	if grantDigest(call.token) == nil {
		c.Header("WWW-Authenticate", "Bearer")
		return call, grantUntrusted()
	}
	host := r.Host
	scheme := "https"
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = host
	}
	if r.TLS == nil && (name == "localhost" || net.ParseIP(name).IsLoopback()) {
		scheme = "http"
	}
	call.base = (&url.URL{Scheme: scheme, Host: host}).String()
	return call, nil
}
func openHandler(db *gorm.DB) core.PublicHandler {
	return func(c *gin.Context) (any, error) {
		i, err := externalCall(c, true)
		if err != nil {
			return nil, err
		}
		tool, ok := lookupSpec(c.Param("tool"))
		if !ok {
			return nil, core.Error(404, "unknown_tool", "没有这个助手操作")
		}
		var raw json.RawMessage
		if err = core.Decode(c.Request, &raw); err != nil {
			return nil, err
		}
		i.tool, i.write = tool.name, tool.write
		i.input, err = tool.parse(raw)
		if err != nil {
			return nil, err
		}
		return i.execute(c.Request.Context(), db)
	}
}

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  struct {
		Name            string          `json:"name"`
		Arguments       json.RawMessage `json:"arguments"`
		ProtocolVersion string          `json:"protocolVersion"`
		Capabilities    json.RawMessage `json:"capabilities"`
		ClientInfo      json.RawMessage `json:"clientInfo"`
		Metadata        json.RawMessage `json:"_meta"`
		Cursor          string          `json:"cursor"`
		RequestID       json.RawMessage `json:"requestId"`
		Reason          string          `json:"reason"`
	} `json:"params"`
}

func rpcError(id json.RawMessage, code int, msg string) gin.H {
	return gin.H{"jsonrpc": "2.0", "id": id, "error": gin.H{"code": code, "message": msg}}
}

var protocolVersions = []string{"2025-11-25", "2025-06-18", "2025-03-26"}

func initialize(version string) gin.H {
	if !slices.Contains(protocolVersions, version) {
		version = protocolVersions[0]
	}
	return gin.H{"protocolVersion": version, "capabilities": gin.H{"tools": gin.H{"listChanged": false}}, "serverInfo": gin.H{"name": "yechuan", "version": "1.0.0"}, "instructions": guidance}
}
func toolResult(value Result, err error, rid string) gin.H {
	var output any = value
	if err != nil {
		code, msg := core.PublicProblem(err)
		output = gin.H{"code": code, "message": msg, "requestId": rid}
	}
	data, _ := json.Marshal(output)
	return gin.H{"content": []gin.H{{"type": "text", "text": string(data)}}, "structuredContent": output, "isError": err != nil}
}

// 无状态 Streamable HTTP。单次请求直接返回 JSON，通知用 202，独立 SSE 流不开放。
func mcpHandler(db *gorm.DB, files *storage.Manager) core.PublicHandler {
	return func(c *gin.Context) (any, error) {
		i, err := externalCall(c, false)
		if err != nil {
			return nil, err
		}
		var r rpcRequest
		if err := core.Decode(c.Request, &r); err != nil {
			return rpcError(nil, -32700, "无法解析 JSON-RPC 请求"), nil
		}
		if r.JSONRPC != "2.0" || r.Method == "" || !validRPCID(r.ID) {
			return rpcError(nil, -32600, "无效的 JSON-RPC 请求"), nil
		}
		if version := c.GetHeader("MCP-Protocol-Version"); version != "" && !slices.Contains(protocolVersions, version) {
			return nil, grantInvalid("客户端协议版本不受支持")
		}
		ctx := storage.WithManager(c.Request.Context(), files)
		var data any
		if len(r.ID) == 0 {
			if !strings.HasPrefix(r.Method, "notifications/") {
				return rpcError(nil, -32600, "调用必须提供请求 ID"), nil
			}
			if _, err := i.execute(ctx, db); err != nil {
				return nil, err
			}
			c.Status(202)
			c.Writer.WriteHeaderNow()
			return nil, nil
		}
		if r.Method != "tools/call" {
			if _, err := i.execute(ctx, db); err != nil {
				return nil, err
			}
		}
		switch r.Method {
		case "initialize":
			data = initialize(r.Params.ProtocolVersion)
		case "ping":
			data = gin.H{}
		case "tools/list":
			list := make([]any, 0, len(catalog))
			for _, spec := range catalog {
				list = append(list, spec.definition())
			}
			data = gin.H{"tools": list}
		case "tools/call":
			name, ok := strings.CutPrefix(r.Params.Name, prefix)
			spec, known := lookupSpec(name)
			if !ok || !known {
				return rpcError(r.ID, -32602, "未提供此工具"), nil
			}
			i.tool, i.write = name, spec.write
			i.input, err = spec.parse(r.Params.Arguments)
			if err != nil {
				return rpcError(r.ID, -32602, err.Error()), nil
			}
			result, err := i.execute(ctx, db)
			if err != nil {
				code, _ := core.PublicProblem(err)
				if code == "invalid_connector_token" || code == "connector_disabled" || code == "connector_rate_limit" {
					return nil, err
				}
			}
			data = toolResult(result, err, i.rid)
		default:
			return rpcError(r.ID, -32601, "未提供此方法"), nil
		}
		return gin.H{"jsonrpc": "2.0", "id": r.ID, "result": data}, nil
	}
}
func validRPCID(id json.RawMessage) bool {
	if len(id) == 0 {
		return true
	}
	if len(id) > 256 || bytes.Equal(id, []byte("null")) {
		return false
	}
	if id[0] == '"' {
		return true
	}
	var n int64
	return json.Unmarshal(id, &n) == nil
}
