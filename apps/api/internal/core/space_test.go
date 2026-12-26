package core

import "testing"

func TestSpaceScopeDoesNotMutateIdentityOrOtherRequests(t *testing.T) {
	user, other, space := ID(), ID(), ID()
	parent := t.Context()
	left := WithSpace(parent, space)
	right := WithSpace(left, other)
	if SpaceID(parent, user) != user || SpaceID(left, user) != space || SpaceID(right, user) != other || SpaceID(WithSpace(left, ""), user) != user {
		t.Fatal("空间选择不得污染其余请求或登录会话")
	}
	if ScopeKey(left, user) == ScopeKey(right, user) || ScopeKey(right, user) == ScopeKey(right, other) || ScopeKey(parent, user) != ScopeKey(WithSpace(parent, user), user) {
		t.Fatal("同一账号的预览凭据未正确区分空间")
	}
}
