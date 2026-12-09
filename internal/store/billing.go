package store

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var (
	// ErrKeyDisabled：key 已被禁用。
	ErrKeyDisabled = errors.New("key disabled")
	// ErrKeyExpired：key 已过期。
	ErrKeyExpired = errors.New("key expired")
	// ErrQuotaExhausted：请求次数已用尽。
	ErrQuotaExhausted = errors.New("request quota exhausted")
)

// ConsumeRequest 原子扣减一次请求额度：仅当 key 存在、启用、未过期且（不限次数或有剩余）时成功。
// 返回扣减后的 key；失败返回 ErrNotFound / ErrKeyDisabled / ErrKeyExpired / ErrQuotaExhausted。
func (s *Store) ConsumeRequest(ctx context.Context, key string) (*APIKey, error) {
	var consumed *APIKey
	err := s.withTx(ctx, func(tx *sql.Tx) error {
		row := tx.QueryRowContext(ctx, `SELECT `+apiKeyCols+` FROM api_keys WHERE key = ?`, key)
		k, err := scanAPIKey(row)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if !k.Enabled {
			return ErrKeyDisabled
		}
		if k.ExpiresAt != nil && time.Now().UTC().After(*k.ExpiresAt) {
			return ErrKeyExpired
		}
		if k.RequestLimit > 0 && k.UsedCount >= k.RequestLimit {
			return ErrQuotaExhausted
		}
		if _, err := tx.ExecContext(ctx, `UPDATE api_keys SET used_count = used_count + 1 WHERE id = ?`, k.ID); err != nil {
			return err
		}
		k.UsedCount++
		consumed = k
		return nil
	})
	return consumed, err
}

// RefundRequest 原子回滚一次扣减（used_count 不低于 0）。
func (s *Store) RefundRequest(ctx context.Context, keyID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE api_keys SET used_count = CASE WHEN used_count > 0 THEN used_count - 1 ELSE 0 END WHERE id = ?`, keyID)
	return err
}

// SetAPIKeyUsedCount 直接设置已用次数（管理端重置用量），不可为负。
func (s *Store) SetAPIKeyUsedCount(ctx context.Context, id int64, used int64) error {
	if used < 0 {
		return errors.New("used_count must be >= 0")
	}
	res, err := s.db.ExecContext(ctx, `UPDATE api_keys SET used_count=? WHERE id=?`, used, id)
	if err != nil {
		return err
	}
	return notFoundIfNoRows(res)
}
