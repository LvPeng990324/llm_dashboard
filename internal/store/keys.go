package store

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"
)

// ErrNotFound 在查询类接口里表示目标行不存在。
var ErrNotFound = errors.New("not found")

// APIKey 是对外签发的调用凭证。时间统一存 UTC。
type APIKey struct {
	ID           int64
	Name         string
	Key          string
	RequestLimit int64 // 0 = 不限次数
	UsedCount    int64
	ExpiresAt    *time.Time
	Enabled      bool
	CreatedAt    time.Time
}

// Remaining 返回剩余可请求次数；nil 表示不限次数。
func (k *APIKey) Remaining() *int64 {
	if k.RequestLimit <= 0 {
		return nil
	}
	r := k.RequestLimit - k.UsedCount
	if r < 0 {
		r = 0
	}
	return &r
}

// Expired 报告 key 是否已过期（无过期时间 = 永不过期）。
func (k *APIKey) Expired() bool {
	return k.ExpiresAt != nil && time.Now().UTC().After(*k.ExpiresAt)
}

func generateKey() (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return "sk-" + hex.EncodeToString(b), nil
}

var apiKeyCols = "id, name, key, request_limit, used_count, expires_at, enabled, created_at"

func scanAPIKey(row interface{ Scan(...any) error }) (*APIKey, error) {
	var (
		k  APIKey
		e  sql.NullTime
		ct time.Time
	)
	if err := row.Scan(&k.ID, &k.Name, &k.Key, &k.RequestLimit, &k.UsedCount, &e, &k.Enabled, &ct); err != nil {
		return nil, err
	}
	if e.Valid {
		t := e.Time.UTC()
		k.ExpiresAt = &t
	}
	k.CreatedAt = ct.UTC()
	return &k, nil
}

// CreateAPIKey 签发一个新 key；expiresAt 可为 nil（永不过期），name 可为空（仅备注）。
func (s *Store) CreateAPIKey(ctx context.Context, name string, requestLimit int64, expiresAt *time.Time) (*APIKey, error) {
	if requestLimit < 0 {
		return nil, fmt.Errorf("request_limit must be >= 0")
	}
	if expiresAt != nil {
		t := expiresAt.UTC()
		expiresAt = &t
	}
	// 极小概率碰撞时重试
	var key string
	for range 5 {
		k, err := generateKey()
		if err != nil {
			return nil, err
		}
		_, err = s.db.ExecContext(ctx, `INSERT INTO api_keys (name, key, request_limit, expires_at) VALUES (?, ?, ?, ?)`,
			name, k, requestLimit, expiresAt)
		if err == nil {
			key = k
			break
		}
		if !strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return nil, err
		}
	}
	if key == "" {
		return nil, fmt.Errorf("generate unique key: exhausted retries")
	}
	return s.FindAPIKeyByValue(ctx, key)
}

// CreateAPIKeyFromTemplate 按模板参数签发 key：次数与有效期取自模板，
// 有效期从签发时刻起算（TTLSeconds = 0 表示永不过期）。模板不存在返回 ErrNotFound。
// name 仅作备注（可为空，允许重复）。
func (s *Store) CreateAPIKeyFromTemplate(ctx context.Context, templateID int64, name string) (*APIKey, error) {
	t, err := s.GetKeyTemplate(ctx, templateID)
	if err != nil {
		return nil, err
	}
	var expiresAt *time.Time
	if t.TTLSeconds > 0 {
		e := time.Now().UTC().Add(time.Duration(t.TTLSeconds) * time.Second)
		expiresAt = &e
	}
	return s.CreateAPIKey(ctx, name, t.RequestLimit, expiresAt)
}

// FindAPIKeyByValue 按明文 key 查询；未找到返回 ErrNotFound。
func (s *Store) FindAPIKeyByValue(ctx context.Context, key string) (*APIKey, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+apiKeyCols+` FROM api_keys WHERE key = ?`, key)
	k, err := scanAPIKey(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return k, err
}

// ListAPIKeys 按 id 倒序列出全部 key。
func (s *Store) ListAPIKeys(ctx context.Context) ([]APIKey, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+apiKeyCols+` FROM api_keys ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var list []APIKey
	for rows.Next() {
		k, err := scanAPIKey(rows)
		if err != nil {
			return nil, err
		}
		list = append(list, *k)
	}
	return list, rows.Err()
}

// GetAPIKey 按 id 查询。
func (s *Store) GetAPIKey(ctx context.Context, id int64) (*APIKey, error) {
	row := s.db.QueryRowContext(ctx, `SELECT `+apiKeyCols+` FROM api_keys WHERE id = ?`, id)
	k, err := scanAPIKey(row)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	return k, err
}

// UpdateAPIKey 更新名称、额度、过期时间与启停。
func (s *Store) UpdateAPIKey(ctx context.Context, id int64, name string, requestLimit int64, expiresAt *time.Time, enabled bool) error {
	if requestLimit < 0 {
		return fmt.Errorf("request_limit must be >= 0")
	}
	if expiresAt != nil {
		t := expiresAt.UTC()
		expiresAt = &t
	}
	res, err := s.db.ExecContext(ctx, `UPDATE api_keys SET name=?, request_limit=?, expires_at=?, enabled=? WHERE id=?`,
		name, requestLimit, expiresAt, enabled, id)
	if err != nil {
		return err
	}
	return notFoundIfNoRows(res)
}

// DeleteAPIKey 删除 key。
func (s *Store) DeleteAPIKey(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, `DELETE FROM api_keys WHERE id=?`, id)
	if err != nil {
		return err
	}
	return notFoundIfNoRows(res)
}

func notFoundIfNoRows(res sql.Result) error {
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
