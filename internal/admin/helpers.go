package admin

import (
	"net/http"
	"strconv"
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

// keyPayload 是编辑 key 的请求体：有效期按秒给出（前端用「数字 + 分钟/小时/天」换算），
// 保存时按当前时间重算到期时刻。
type keyPayload struct {
	Name         string `json:"name"`
	RequestLimit int64  `json:"request_limit"`
	TTLSeconds   int64  `json:"ttl_seconds"`
	Enabled      *bool  `json:"enabled"`
}

// keyCreatePayload 是签发 key 的请求体：只选模板，name 选填（备注，可为空且允许重复）。
type keyCreatePayload struct {
	TemplateID int64  `json:"template_id"`
	Name       string `json:"name"`
}

var errInvalidTTL = &httpxError{"ttl_seconds must be >= 0"}

type httpxError struct{ msg string }

func (e *httpxError) Error() string { return e.msg }

// expiresTime 计算过期时间；0 秒表示永不过期，负数为非法输入。
func (p *keyPayload) expiresTime() (*time.Time, error) {
	if p.TTLSeconds < 0 {
		return nil, errInvalidTTL
	}
	if p.TTLSeconds == 0 {
		return nil, nil
	}
	t := time.Now().UTC().Add(time.Duration(p.TTLSeconds) * time.Second)
	return &t, nil
}

// keyTemplateView 是模板的展示结构。
type keyTemplateView struct {
	ID           int64     `json:"id"`
	Name         string    `json:"name"`
	RequestLimit int64     `json:"request_limit"`
	TTLSeconds   int64     `json:"ttl_seconds"`
	CreatedAt    time.Time `json:"created_at"`
}

func toKeyTemplateView(t *store.KeyTemplate) keyTemplateView {
	return keyTemplateView{
		ID: t.ID, Name: t.Name, RequestLimit: t.RequestLimit,
		TTLSeconds: t.TTLSeconds, CreatedAt: t.CreatedAt,
	}
}

// keyTemplatePayload 是新建 / 编辑模板的请求体。
type keyTemplatePayload struct {
	Name         string `json:"name"`
	RequestLimit int64  `json:"request_limit"`
	TTLSeconds   int64  `json:"ttl_seconds"`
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
