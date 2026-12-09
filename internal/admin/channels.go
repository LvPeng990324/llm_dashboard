package admin

import (
	"errors"
	"net/http"
	"strings"

	"llmrelay/internal/httpx"
	"llmrelay/internal/store"
)

// channelPayload 是创建 / 更新渠道的请求体。
type channelPayload struct {
	Name         string `json:"name"`
	BaseURL      string `json:"base_url"`
	APIKey       string `json:"api_key"`
	SystemPrompt string `json:"system_prompt"` // 前置系统提示词，空串表示清空
	Priority     int    `json:"priority"`
	Enabled      *bool  `json:"enabled"`
	Models       string `json:"models"` // 换行或逗号分隔
}

func (p *channelPayload) normalize() {
	p.Name = strings.TrimSpace(p.Name)
	p.BaseURL = strings.TrimSpace(p.BaseURL)
	p.APIKey = strings.TrimSpace(p.APIKey)
	p.SystemPrompt = strings.TrimSpace(p.SystemPrompt)
}

// parseModels 把换行/逗号分隔的模型字符串拆成条目列表。
// 每行支持「别名=上游名」语法（如 deepseek-flash=deepseek-v4.1-flash），
// 等号左边是下游请求用的名字，右边是上游真实名；不带等号则两名相同。
func parseModels(s string) []store.ChannelModelEntry {
	s = strings.ReplaceAll(s, "\r", "")
	parts := strings.FieldsFunc(s, func(r rune) bool { return r == '\n' || r == ',' })
	out := make([]store.ChannelModelEntry, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if alias, model, ok := strings.Cut(p, "="); ok {
			alias, model = strings.TrimSpace(alias), strings.TrimSpace(model)
			if alias == "" || model == "" {
				continue // 残缺的映射行直接跳过
			}
			out = append(out, store.ChannelModelEntry{Model: model, Alias: alias})
			continue
		}
		out = append(out, store.ChannelModelEntry{Model: p})
	}
	return out
}

type channelAPI struct{ store *store.Store }

// list GET /api/channels
func (h channelAPI) list(w http.ResponseWriter, r *http.Request) {
	channels, err := h.store.ListChannels(r.Context())
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	out := make([]map[string]any, 0, len(channels))
	for _, c := range channels {
		models, err := h.store.ListChannelModels(r.Context(), c.ID)
		if err != nil {
			httpx.InternalError(w, err)
			return
		}
		out = append(out, map[string]any{
			"id":            c.ID,
			"name":          c.Name,
			"base_url":      c.BaseURL,
			"api_key":       c.APIKey, // 已打码
			"system_prompt": c.SystemPrompt,
			"priority":      c.Priority,
			"enabled":       c.Enabled,
			"models":        models,
			"created_at":    c.CreatedAt,
		})
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out})
}

// create POST /api/channels
func (h channelAPI) create(w http.ResponseWriter, r *http.Request) {
	var p channelPayload
	if !httpx.DecodeJSON(w, r, &p) {
		return
	}
	p.normalize()
	if p.Name == "" || p.BaseURL == "" || p.APIKey == "" {
		httpx.Error(w, http.StatusBadRequest, "name, base_url, api_key are required")
		return
	}
	if !strings.HasPrefix(p.BaseURL, "http://") && !strings.HasPrefix(p.BaseURL, "https://") {
		httpx.Error(w, http.StatusBadRequest, "base_url must start with http:// or https://")
		return
	}
	c, err := h.store.CreateChannel(r.Context(), p.Name, p.BaseURL, p.APIKey, p.SystemPrompt, p.Priority)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	if len(p.Models) > 0 {
		if err := h.store.SetChannelModels(r.Context(), c.ID, parseModels(p.Models)); err != nil {
			httpx.InternalError(w, err)
			return
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"id": c.ID})
}

// update PUT /api/channels/{id}（api_key 留空表示保持不变）
func (h channelAPI) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var p channelPayload
	if !httpx.DecodeJSON(w, r, &p) {
		return
	}
	p.normalize()
	c, err := h.store.GetChannel(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "channel not found")
		return
	}
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	if p.Name != "" {
		c.Name = p.Name
	}
	if p.BaseURL != "" {
		c.BaseURL = p.BaseURL
	}
	if p.APIKey != "" {
		c.APIKey = p.APIKey
	}
	// 提示词允许显式置空以清除，因此不做「非空才覆盖」处理
	c.SystemPrompt = p.SystemPrompt
	c.Priority = p.Priority
	if p.Enabled != nil {
		c.Enabled = *p.Enabled
	}
	if err := h.store.UpdateChannel(r.Context(), c); err != nil {
		httpx.InternalError(w, err)
		return
	}
	if p.Models != "" {
		if err := h.store.SetChannelModels(r.Context(), c.ID, parseModels(p.Models)); err != nil {
			httpx.InternalError(w, err)
			return
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// delete DELETE /api/channels/{id}
func (h channelAPI) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := h.store.DeleteChannel(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.Error(w, http.StatusNotFound, "channel not found")
			return
		}
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// setModels PUT /api/channels/{id}/models：全量替换渠道模型列表。
func (h channelAPI) setModels(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var p struct {
		Models string `json:"models"` // 与 create/update 相同语法：每行「别名=上游名」或纯模型名
	}
	if !httpx.DecodeJSON(w, r, &p) {
		return
	}
	if err := h.store.SetChannelModels(r.Context(), id, parseModels(p.Models)); err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}
