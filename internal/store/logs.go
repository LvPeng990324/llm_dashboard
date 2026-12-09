package store

import (
	"context"
	"database/sql"
	"time"
)

// withTx 在单个事务里执行 fn；fn 返回 error 时回滚。
// SQLite 单写者，MaxOpenConns(1) 下事务串行执行。
func (s *Store) withTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		tx.Rollback()
		return err
	}
	return tx.Commit()
}

// RequestLog 是一次转发请求的摘要（不存报文，只记计费与排障所需字段）。
type RequestLog struct {
	ID          int64
	RequestID   string
	KeyID       *int64
	KeyName     string
	Model       string
	Stream      bool
	Status      string // success / failed
	HTTPStatus  *int
	Error       string
	LatencyMS   int64
	CreatedAt   time.Time
}

// InsertRequestLog 落一条请求日志。
func (s *Store) InsertRequestLog(ctx context.Context, l RequestLog) error {
	_, err := s.db.ExecContext(ctx, `
INSERT INTO request_logs (request_id, key_id, key_name, model, stream, status, http_status, error, latency_ms)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		l.RequestID, l.KeyID, l.KeyName, l.Model, l.Stream, l.Status, l.HTTPStatus, l.Error, l.LatencyMS)
	return err
}

// DeleteLogsBefore 删除指定时间之前的日志，返回删除行数。
func (s *Store) DeleteLogsBefore(ctx context.Context, cutoff time.Time) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM request_logs WHERE created_at < ?`, cutoff)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
