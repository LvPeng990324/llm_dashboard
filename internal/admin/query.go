package admin

import (
	"errors"
	"net/http"
	"time"

	"llmrelay/internal/httpx"
	"llmrelay/internal/store"
)

// queryByKey 是用户查询页的免登录接口：只输入 api key 本身，返回过期时间与剩余次数。
// GET /api/public/query?key=sk-xxx
func (h *Handler) queryByKey(w http.ResponseWriter, r *http.Request) {
	key := r.URL.Query().Get("key")
	if key == "" {
		httpx.Error(w, http.StatusBadRequest, "key is required")
		return
	}
	k, err := h.keys.store.FindAPIKeyByValue(r.Context(), key)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "key not found")
		return
	}
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, keyQueryView{
		Name:         k.Name,
		RequestLimit: k.RequestLimit,
		UsedCount:    k.UsedCount,
		Remaining:    k.Remaining(),
		ExpiresAt:    k.ExpiresAt,
		Expired:      k.Expired(),
		Enabled:      k.Enabled,
	})
}

// keyQueryView 是用户查询页返回的字段（不回显 key 明文与 id）。
type keyQueryView struct {
	Name         string     `json:"name"`
	RequestLimit int64      `json:"request_limit"`
	UsedCount    int64      `json:"used_count"`
	Remaining    *int64     `json:"remaining"`
	ExpiresAt    *time.Time `json:"expires_at"`
	Expired      bool       `json:"expired"`
	Enabled      bool       `json:"enabled"`
}
