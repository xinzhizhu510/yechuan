package aiadmin

import (
	"context"
	"time"

	"gorm.io/gorm"
)

func (callView) TableName() string { return "ai_calls" }

func recordCall(ctx context.Context, tx *gorm.DB, c callView) error {
	return tx.WithContext(ctx).Create(&c).Error
}

func settleCall(ctx context.Context, db *gorm.DB, id string, fields map[string]any) error {
	return db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		// 幂等终态。中止和正常完成竞速时，稍后的结果不能覆盖先前的结算。
		return tx.WithContext(ctx).Model(&callView{}).Where("id=? AND status='running'", id).Updates(fields).Error
	})
}

type runningCalls struct {
	Total int `gorm:"column:total"`
	Mine  int `gorm:"column:mine"`
}

func countRunning(ctx context.Context, tx *gorm.DB, uid string, now time.Time) (runningCalls, error) {
	var active runningCalls
	// 进程异常退出时兜底释放并发。所有实际预留仍计入当日及当月额度。
	if err := tx.WithContext(ctx).Model(&callView{}).Where("status='running' AND started_at<=?", now.Add(-maxLifetime)).Update("status", "expired").Error; err != nil {
		return active, err
	}
	err := tx.WithContext(ctx).Model(&callView{}).Where("status='running'").
		Select("COUNT(*) AS total,COUNT(IF(user_id=?,1,NULL)) AS mine", uid).Scan(&active).Error
	return active, err
}

type periodCount struct {
	Today int `gorm:"column:today"`
	Month int `gorm:"column:month_calls"`
}

func countPeriod(ctx context.Context, tx *gorm.DB, space string, day, month time.Time) (periodCount, error) {
	var used periodCount
	q := tx.WithContext(ctx).Model(&callView{}).Where("started_at>=?", month)
	if space != "" {
		q = q.Where("space_id=?", space)
	}
	err := q.Select("COUNT(*) AS month_calls,COUNT(IF(started_at>=?,1,NULL)) AS today", day).Scan(&used).Error
	return used, err
}

func queryUsage(ctx context.Context, tx *gorm.DB, space, uid string, page, size int, now time.Time) (usageView, error) {
	day, month := starts(now)
	q := tx.WithContext(ctx).Model(&callView{})
	if space != "" {
		q = q.Where("space_id=?", space)
	}
	if uid != "" {
		q = q.Where("user_id=?", uid)
	}
	var sums struct {
		Total   int64 `gorm:"column:total"`
		Today   int64 `gorm:"column:today"`
		Month   int64 `gorm:"column:month_calls"`
		Unknown int64 `gorm:"column:unknown_count"`
		In      int64 `gorm:"column:input_tokens"`
		Out     int64 `gorm:"column:output_tokens"`
	}
	result := usageView{Page: page, PageSize: size, Items: []callView{}}
	if err := q.Session(&gorm.Session{}).Select(`COUNT(*) AS total,COUNT(IF(started_at>=?,1,NULL)) AS today,
 COUNT(IF(started_at>=?,1,NULL)) AS month_calls,COUNT(*)-COUNT(input_tokens) AS unknown_count,
 COALESCE(SUM(input_tokens),0) AS input_tokens,COALESCE(SUM(output_tokens),0) AS output_tokens`, day, month).
		Scan(&sums).Error; err != nil {
		return result, err
	}
	result.Total, result.Today, result.Month = sums.Total, sums.Today, sums.Month
	result.Unknown, result.InputTokens, result.OutputTokens = sums.Unknown, sums.In, sums.Out
	err := q.Order("started_at DESC,id DESC").Offset((page - 1) * size).Limit(size).Find(&result.Items).Error
	for i := range result.Items {
		c := &result.Items[i]
		if c.Status == "running" && now.Sub(c.StartedAt) >= maxLifetime {
			c.Status = "expired"
		}
	}
	return result, err
}
