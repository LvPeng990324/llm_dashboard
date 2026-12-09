package admin

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"llmrelay/internal/store"
)

// keyView 是管理端与用户查询页共用的 key 展示结构。
type keyView struct {
	ID           int64      `json:"id"`
	Name         string     `json:"name"`
	Key          string     `json:"key"`
	RequestLimit int64      `json:"request_limit"`
	UsedCount    int64      `json:"used_count"`
	Remaining    *int64     `json:"remaining"`
	ExpiresAt    *time.Time `json:"expires_at"`
	Expired      bool       `json:"expired"`
	Enabled      bool       `json:"enabled"`
	CreatedAt    time.Time  `json:"created_at"`
}

func toKeyView(k *store.APIKey) keyView {
	return keyView{
		ID: k.ID, Name: k.Name, Key: k.Key,
		RequestLimit: k.RequestLimit, UsedCount: k.UsedCount, Remaining: k.Remaining(),
		ExpiresAt: k.ExpiresAt, Expired: k.Expired(), Enabled: k.Enabled, CreatedAt: k.CreatedAt,
	}
}

// keyPayload 是创建 / 更新 key 的请求体。
// 过期时间用 ExpiresInDays（从当前时间起算的天数，0 = 永不过期）；
// ExpiresAt 仍保留兼容旧调用方，两者都给时优先 ExpiresInDays。
type keyPayload struct {
	Name         string  `json:"name"`
	RequestLimit int64   `json:"request_limit"`
	ExpiresInDays *int64 `json:"expires_in_days"`
	ExpiresAt    *string `json:"expires_at"`
	Enabled      *bool   `json:"enabled"`
}

var (
	errInvalidExpiresAt   = &httpxError{"invalid expires_at, expect RFC3339 or YYYY-MM-DD"}
	errInvalidExpiresDays = &httpxError{"expires_in_days must be >= 0"}
)

type httpxError struct{ msg string }

func (e *httpxError) Error() string { return e.msg }

// expiresTime 计算过期时间；0 天 / 空值表示永不过期，负数为非法输入。
func (p *keyPayload) expiresTime() (*time.Time, error) {
	if p.ExpiresInDays != nil {
		if *p.ExpiresInDays < 0 {
			return nil, errInvalidExpiresDays
		}
		if *p.ExpiresInDays == 0 {
			return nil, nil
		}
		t := time.Now().UTC().AddDate(0, 0, int(*p.ExpiresInDays))
		return &t, nil
	}
	if p.ExpiresAt == nil || strings.TrimSpace(*p.ExpiresAt) == "" {
		return nil, nil
	}
	s := strings.TrimSpace(*p.ExpiresAt)
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.ParseInLocation(layout, s, time.Local); err == nil {
			u := t.UTC()
			return &u, nil
		}
	}
	return nil, errInvalidExpiresAt
}

// parseID 从 URL 路径参数取 id。
func parseID(r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(chiURLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, false
	}
	return id, true
}

// chiURLParam 取 chi 路径参数；由 RegisterRoutes 初始化，测试可替换。
var chiURLParam = func(r *http.Request, name string) string { return "" }
