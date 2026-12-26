package core

import "context"

type spaceKey struct{}

// WithSpace 只记录本次请求选择的空间。成员身份与文集角色必须在业务事务内另行校验。
func WithSpace(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, spaceKey{}, id)
}

// SpaceID 未选择团队时只使用本人的个人空间，不从共享会话读取上一次访问的团队。
func SpaceID(ctx context.Context, uid string) string {
	if id, _ := ctx.Value(spaceKey{}).(string); id != "" {
		return id
	}
	return uid
}

// ScopeKey 将只可在预览所在空间提交的操作同时绑定到账号和空间。
func ScopeKey(ctx context.Context, uid string) string {
	return uid + "/" + SpaceID(ctx, uid)
}
