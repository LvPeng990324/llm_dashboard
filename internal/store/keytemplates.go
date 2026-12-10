package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// KeyTemplate 是签发 API Key 的参数模板：次数上限 + 有效时长。
// 有效期以秒存储（前端按分钟 / 小时 / 天填写）；签发时按模板快照成独立 key，
// 之后改模板不影响已签发的 key。
type KeyTemplate struct {
	ID           int64
	Name         string
	RequestLimit int64 // 0 = 不限次数
	TTLSeconds   int64 // 0 = 永不过期
	CreatedAt    time.Time
}

var keyTemplateCols = "id, name, request_limit, ttl_seconds, created_at"

func scanKeyTemplate(row interface{ Scan(...any) error }) (*KeyTemplate, error) {
	var t KeyTemplate
	var ct time.Time
	if err := row.Scan(&t.ID, &t.Name, &t.RequestLimit, &t.TTLSeconds, &ct); err != nil {
		return nil, err
	}
	t.CreatedAt = ct.UTC()
	return &t, nil
}

func validateKeyTemplateParams(requestLimit, ttlSeconds int64) error {
	if requestLimit < 0 {
		return fmt.Errorf("request_limit must be >= 0")
	}
	if ttlSeconds < 0 {
		return fmt.Errorf("ttl_seconds must be >= 0")
	}
	return nil
}

// CreateKeyTemplate 新建模板。
func (s *Store) CreateKeyTemplate(ctx context.Context, name string, requestLimit, ttlSeconds int64) (*KeyTemplate, error) {
	if err := validateKeyTemplateParams(requestLimit, ttlSeconds); err != nil {
		return nil, err
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO key_templates (name, request_limit, ttl_seconds) VALUES (?, ?, ?)`,
		name, requestLimit, ttlSeconds)
	if err != nil {
		return nil, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	return s.GetKeyTemplate(ctx, id)
}

// ListKeyTemplates 按 id 正序列出全部模板（签发时选择顺序与创建顺序一致）。
func (s *Store) ListKeyTemplates(ctx context.Context) ([]KeyTemplate, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+keyTemplateCols+` FROM key_templates ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []KeyTemplate
	for rows.Next() {
		t, err := scanKeyTemplate(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *t)
	}
	return list, rows.Err()
}

// GetKeyTemplate 按 id 查询；未找到返回 ErrNotFound。
func (s *Store) GetKeyTemplate(ctx context.Context, id int64) (*KeyTemplate, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+keyTemplateCols+` FROM key_templates WHERE id = ?`, id)
	t, err := scanKeyTemplate(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return t, err
}

// UpdateKeyTemplate 更新模板参数。
func (s *Store) UpdateKeyTemplate(ctx context.Context, id int64, name string, requestLimit, ttlSeconds int64) error {
	if err := validateKeyTemplateParams(requestLimit, ttlSeconds); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `UPDATE key_templates SET name=?, request_limit=?, ttl_seconds=? WHERE id=?`,
		name, requestLimit, ttlSeconds, id)
	if err != nil {
		return err
	}
	return notFoundIfNoRows(res)
}

// DeleteKeyTemplate 删除模板；已签发的 key 不受影响。
func (s *Store) DeleteKeyTemplate(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM key_templates WHERE id=?`, id)
	if err != nil {
		return err
	}
	return notFoundIfNoRows(res)
}
