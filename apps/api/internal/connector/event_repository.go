package connector

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"log/slog"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"yechuan/internal/core"
	"yechuan/internal/team"
)

type event struct {
	Target       string    `gorm:"-" json:"target,omitempty"`
	ID           string    `gorm:"column:id;primaryKey" json:"id"`
	GrantID      string    `gorm:"column:connection_id" json:"connectionId"`
	Connection   string    `gorm:"column:connection_name" json:"connection"`
	GrantVersion int       `gorm:"column:grant_version" json:"-"`
	UID          string    `gorm:"column:user_id" json:"-"`
	User         string    `gorm:"column:actor" json:"user"`
	Tool         string    `gorm:"column:tool" json:"tool"`
	State        string    `gorm:"column:state" json:"state"`
	Code         string    `gorm:"column:code" json:"code"`
	SpaceID      string    `gorm:"column:space_id" json:"spaceId"`
	BookID       string    `gorm:"column:book_id" json:"bookId"`
	NodeID       string    `gorm:"column:node_id" json:"nodeId"`
	ParentID     string    `gorm:"column:parent_id" json:"-"`
	Created      time.Time `gorm:"column:created" json:"createdAt"`
	Expires      time.Time `gorm:"column:expires" json:"expiresAt"`
	RequestID    string    `gorm:"column:request_id" json:"requestId"`
	Elapsed      int64     `gorm:"column:elapsed" json:"elapsed"`
	Redactions   int       `gorm:"column:redactions" json:"redactions"`
	Attachments  int       `gorm:"column:attachments" json:"attachments"`
	Version      int       `gorm:"column:version" json:"version"`
	Action       string    `gorm:"column:action" json:"action"`
	Key          string    `gorm:"column:op_key" json:"-"`
	Digest       string    `gorm:"column:digest" json:"-"`
	Impact       string    `gorm:"column:impact" json:"-"`
	AssetID      string    `gorm:"column:asset_id" json:"-"`
}

func (event) TableName() string { return "connector_events" }

// 原始请求和正文不进审计表；暂存仅保留已检查的附件或待用户确认的脱敏提案。
type staged struct {
	ID           string    `gorm:"column:id;primaryKey"`
	GrantID      string    `gorm:"column:connection_id"`
	GrantVersion int       `gorm:"column:grant_version"`
	SpaceID      string    `gorm:"column:space_id"`
	BookID       string    `gorm:"column:book_id"`
	Kind         string    `gorm:"column:kind"`
	Expires      time.Time `gorm:"column:expires"`
	Payload      []byte    `gorm:"column:payload"`
}

func (staged) TableName() string { return "connector_staged" }
func MigrateEvents(ctx context.Context, db *gorm.DB) error {
	for _, q := range []string{
		`CREATE TABLE IF NOT EXISTS connector_events (
 id CHAR(32) PRIMARY KEY,connection_id CHAR(32) NOT NULL,connection_name VARCHAR(255) NOT NULL,grant_version INT NOT NULL,user_id CHAR(32) NOT NULL,actor VARCHAR(255) NOT NULL,tool VARCHAR(48) NOT NULL,state VARCHAR(32) NOT NULL,code VARCHAR(96) NOT NULL,
 space_id CHAR(32) NOT NULL,book_id CHAR(32) NOT NULL,node_id CHAR(32) NOT NULL,parent_id CHAR(32) NOT NULL,created DATETIME(6) NOT NULL,expires DATETIME(6) NOT NULL,request_id CHAR(32) NOT NULL,elapsed BIGINT NOT NULL,redactions INT NOT NULL,attachments INT NOT NULL,version INT NOT NULL,action VARCHAR(32) NOT NULL,op_key CHAR(64) CHARACTER SET ascii COLLATE ascii_bin NOT NULL,digest CHAR(64) NOT NULL,impact CHAR(64) NOT NULL,asset_id CHAR(32) NOT NULL,
 UNIQUE KEY(connection_id,op_key),INDEX(user_id,state,expires),INDEX(space_id,created),INDEX(created)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
		`CREATE TABLE IF NOT EXISTS connector_staged (id CHAR(32) PRIMARY KEY,connection_id CHAR(32) NOT NULL,grant_version INT NOT NULL,space_id CHAR(32) NOT NULL,book_id CHAR(32) NOT NULL,kind VARCHAR(16) NOT NULL,expires DATETIME(6) NOT NULL,payload LONGBLOB NOT NULL,INDEX(expires)) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4`,
	} {
		if err := db.WithContext(ctx).Exec(q).Error; err != nil {
			return err
		}
	}
	return EventsReady(ctx, db)
}
func EventsReady(ctx context.Context, db *gorm.DB) error {
	rows, err := db.WithContext(ctx).Raw("SELECT e.op_key,e.grant_version,s.expires FROM connector_events e,connector_staged s LIMIT 0").Rows()
	if err != nil {
		return err
	}
	return rows.Close()
}
func (e *event) normalize() {
	if e.State == "needs_confirmation" && !e.Expires.After(time.Now()) {
		e.State = "expired"
	}
}
func findEvent(ctx context.Context, tx *gorm.DB, filter event, lock bool) (event, error) {
	var e event
	q := tx.WithContext(ctx).Where(&filter)
	if lock {
		q = q.Clauses(clause.Locking{Strength: "UPDATE"})
	}
	err := q.Take(&e).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return event{}, nil
	}
	e.normalize()
	return e, err
}
func writeEvent(ctx context.Context, tx *gorm.DB, e event) error {
	return tx.WithContext(ctx).Create(&e).Error
}
func completeEvent(ctx context.Context, tx *gorm.DB, e event) error {
	r := tx.WithContext(ctx).Model(&event{}).Where("id=? AND state='needs_confirmation' AND expires>?", e.ID, time.Now().UTC()).Updates(map[string]any{"state": e.State, "version": e.Version})
	if r.Error != nil {
		return r.Error
	}
	if r.RowsAffected != 1 {
		return expired()
	}
	return dropStage(ctx, tx, e.ID)
}
func putStage(ctx context.Context, tx *gorm.DB, e event, id, kind string, payload []byte) error {
	return tx.WithContext(ctx).Create(&staged{ID: id, GrantID: e.GrantID, GrantVersion: e.GrantVersion, SpaceID: e.SpaceID, BookID: e.BookID, Kind: kind, Expires: e.Expires, Payload: payload}).Error
}
func getStage(ctx context.Context, tx *gorm.DB, e event, id, kind string) ([]byte, error) {
	var s staged
	err := tx.WithContext(ctx).Where("id=? AND connection_id=? AND grant_version=? AND space_id=? AND book_id=? AND kind=? AND expires>?", id, e.GrantID, e.GrantVersion, e.SpaceID, e.BookID, kind, time.Now().UTC()).Take(&s).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, expired()
	}
	return s.Payload, err
}
func dropStage(ctx context.Context, tx *gorm.DB, id string) error {
	return tx.WithContext(ctx).Where("id=?", id).Delete(&staged{}).Error
}
func expired() error {
	return core.Error(409, "request_expired", "请求已处理、已失效或授权发生变化，请重新发起")
}

type changes struct {
	Shares int `json:"shares"`
	Books  int `json:"bookShares"`
	Public int `json:"publicShares"`
	digest string
}

func shareImpact(ctx context.Context, tx *gorm.DB, e event) (changes, error) {
	var s []struct {
		ID     string `gorm:"column:id"`
		NodeID string `gorm:"column:node_id"`
		Mode   string `gorm:"column:mode"`
	}
	err := tx.WithContext(ctx).Table("share_links").Select("id,node_id,mode").Where("book_id=? AND (node_id='' OR node_id=?) AND fixed=0 AND revoked=0 AND (expires_at IS NULL OR expires_at>?) AND (max_visits=0 OR visits<max_visits)", e.BookID, e.NodeID, time.Now().UTC()).Order("id").Find(&s).Error
	c := changes{Shares: len(s)}
	h := sha256.New()
	for _, v := range s {
		h.Write([]byte(v.ID + v.NodeID + v.Mode))
		if v.NodeID == "" {
			c.Books++
		}
		if v.Mode == "public" {
			c.Public++
		}
	}
	c.digest = hex.EncodeToString(h.Sum(nil))
	return c, err
}

type filterEvents struct {
	level, uid, space, grant, tool, state, keyword string
	page, size                                     int
	from, to                                       time.Time
	pending                                        bool
}

func listEvents(ctx context.Context, tx *gorm.DB, f filterEvents) (any, error) {
	q := tx.WithContext(ctx).Model(&event{})
	if f.keyword != "" {
		q = q.Where("(LOCATE(?,connection_name)>0 OR LOCATE(?,actor)>0)", f.keyword, f.keyword)
	}
	if f.uid != "" {
		q = q.Where("user_id=?", f.uid)
	}
	if f.space != "" {
		q = q.Where("space_id=?", f.space)
	}
	if f.grant != "" {
		q = q.Where("connection_id=?", f.grant)
	}
	if f.tool != "" {
		q = q.Where("tool=?", f.tool)
	}
	switch f.state {
	case "expired":
		q = q.Where("(state='expired' OR (state='needs_confirmation' AND expires<=?))", time.Now().UTC())
	case waiting:
		f.pending = true
	case "":
	default:
		q = q.Where("state=?", f.state)
	}
	if !f.from.IsZero() {
		q = q.Where("created>=?", f.from)
	}
	if !f.to.IsZero() {
		q = q.Where("created<?", f.to)
	}
	order := "created DESC,id DESC"
	if f.pending {
		q = q.Where("state='needs_confirmation' AND expires>?", time.Now().UTC())
		order = "expires,id"
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		return nil, err
	}
	rows := []event{}
	if err := q.Order(order).Offset((f.page - 1) * f.size).Limit(f.size).Find(&rows).Error; err != nil {
		return nil, err
	}
	for i := range rows {
		rows[i].normalize()
	}
	if f.level == "mine" {
		if err := labelEvents(ctx, tx, f.uid, rows); err != nil {
			return nil, err
		}
	}
	return map[string]any{"items": rows, "page": f.page, "pageSize": f.size, "total": total}, nil
}

// 标题不持久化。按当前可见版本补充本人的列表，团队和平台审计不返回私有标题。
func labelEvents(ctx context.Context, tx *gorm.DB, uid string, rows []event) error {
	bySpace := map[string][]string{}
	for _, e := range rows {
		if e.NodeID != "" {
			bySpace[e.SpaceID] = append(bySpace[e.SpaceID], e.NodeID)
		}
	}
	labels := map[string]string{}
	for space, ids := range bySpace {
		var targets []struct {
			ID    string `gorm:"column:id"`
			Book  string `gorm:"column:book"`
			Title string `gorm:"column:title"`
		}
		scope := team.SearchableBooks(core.WithSpace(ctx, space), tx, uid, "")
		err := tx.WithContext(ctx).Table("(?) AS visible", scope).Select("n.id,visible.name AS book,v.title").
			Joins("JOIN nodes n ON n.book_id=visible.id AND n.trash_root=''").
			Joins("JOIN node_versions v ON v.node_id=n.id AND v.version=IF(visible.can_edit,n.version,n.published)").
			Where("n.id IN ?", ids).Find(&targets).Error
		if err != nil {
			return err
		}
		for _, t := range targets {
			labels[t.ID] = safeLabel(t.Book) + " / " + safeLabel(t.Title)
		}
	}
	for i := range rows {
		rows[i].Target = labels[rows[i].NodeID]
	}
	return nil
}
func removeExpired(ctx context.Context, db *gorm.DB) error {
	now := time.Now().UTC()
	if err := db.WithContext(ctx).Where("expires<=?", now).Delete(&staged{}).Error; err != nil {
		return err
	}
	if err := db.WithContext(ctx).Model(&event{}).Where("state='needs_confirmation' AND expires<=?", now).Update("state", "expired").Error; err != nil {
		return err
	}
	p, err := PlatformPolicy(ctx, db)
	if err != nil {
		return err
	}
	if p.RetentionDays < 1 {
		return nil
	}
	return db.WithContext(ctx).Where("created<?", now.AddDate(0, 0, -p.RetentionDays)).Delete(&event{}).Error
}
func Cleanup(ctx context.Context, db *gorm.DB) {
	tick := time.NewTicker(time.Minute)
	defer tick.Stop()
	for {
		if err := removeExpired(ctx, db); err != nil && ctx.Err() == nil {
			slog.Warn("助手临时资料清理失败")
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}
