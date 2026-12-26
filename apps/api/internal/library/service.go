package library

import (
	"context"

	"gorm.io/gorm"

	"yechuan/internal/core"
	"yechuan/internal/team"
)

// 每次请求仅绑定到一个文集和一个事务。写入先锁定文集，权限、版本、资源引用、
// 业务修改和审计均使用该事务，任一错误由统一事务入口回滚。
type service struct {
	repo   repository
	role   string
	review bool
}

func newService(ctx context.Context, tx *gorm.DB, uid, bookID string, write bool) (service, error) {
	role, review, err := team.Access(ctx, tx, uid, bookID, write)
	if err != nil {
		return service{}, err
	}
	return service{repo: repository{tx: tx, book: bookID, uid: uid}, role: role, review: review}, nil
}

func (s service) manager() bool { return s.role == "admin" || s.role == "owner" }
func (s service) editor() bool  { return s.manager() || s.role == "editor" }

func missing() error {
	return core.Error(404, "node_not_found", "文档或目录不存在，或已无权访问")
}

func forbidden() error {
	return core.Error(403, "node_forbidden", "当前角色没有执行此操作的权限")
}

func invalid(message string) error  { return core.Error(400, "invalid_node", message) }
func conflict(message string) error { return core.Error(409, "state_conflict", message) }

func (s service) nodes(ctx context.Context, id string) ([]node, error) {
	items, err := s.repo.nodes(ctx, id, s.editor(), s.manager())
	if err != nil {
		return nil, err
	}
	if !s.editor() {
		items = readerTree(items)
	}
	return items, nil
}

// 上层文档未发布或被撤下时，提升其可见子节点，且不返回上层文档 ID 或其任何草稿状态。
func readerTree(nodes []node) []node {
	hidden := make(map[string]string)
	for _, n := range nodes {
		if n.Published == 0 {
			hidden[n.ID] = n.ParentID
		}
	}
	out := make([]node, 0, len(nodes))
	for _, n := range nodes {
		if n.Published == 0 {
			continue
		}
		for {
			parent, ok := hidden[n.ParentID]
			if !ok {
				break
			}
			n.ParentID = parent
		}
		n.Position = len(out) + 1
		out = append(out, n)
	}
	return out
}

func (s service) lookup(ctx context.Context, id string) (node, error) {
	items, err := s.nodes(ctx, id)
	if err != nil {
		return node{}, err
	}
	for _, n := range items {
		if n.ID == id {
			return n, nil
		}
	}
	return node{}, missing()
}

func (s service) detail(ctx context.Context, id string, version *int) (document, error) {
	n, err := s.lookup(ctx, id)
	if err != nil {
		return document{}, err
	}
	if n.Deleted {
		return document{}, missing()
	}
	if version != nil {
		if !s.editor() {
			return document{}, forbidden()
		}
		if *version < 1 {
			return document{}, invalid("请指定有效的文档版本")
		}
		n.Version = *version
	}
	return s.repo.snapshot(ctx, n)
}

func (s service) history(ctx context.Context, id string) ([]revision, error) {
	if !s.editor() {
		return nil, forbidden()
	}
	return s.repo.versions(ctx, id)
}
