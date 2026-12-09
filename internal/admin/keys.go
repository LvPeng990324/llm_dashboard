package admin

import (
	"errors"
	"net/http"
	"strings"

	"llmrelay/internal/httpx"
	"llmrelay/internal/store"
)

type keyAPI struct{ store *store.Store }

// list GET /api/keys
func (h keyAPI) list(w http.ResponseWriter, r *http.Request) {
	keys, err := h.store.ListAPIKeys(r.Context())
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	out := make([]keyView, 0, len(keys))
	for i := range keys {
		out = append(out, toKeyView(&keys[i]))
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out})
}

// create POST /api/keys
func (h keyAPI) create(w http.ResponseWriter, r *http.Request) {
	var p keyPayload
	if !httpx.DecodeJSON(w, r, &p) {
		return
	}
	if strings.TrimSpace(p.Name) == "" {
		httpx.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	expiresAt, err := p.expiresTime()
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	k, err := h.store.CreateAPIKey(r.Context(), strings.TrimSpace(p.Name), p.RequestLimit, expiresAt)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toKeyView(k))
}

// get GET /api/keys/{id}
func (h keyAPI) get(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	k, err := h.store.GetAPIKey(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "key not found")
		return
 	}
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toKeyView(k))
}

// update PUT /api/keys/{id}
func (h keyAPI) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var p keyPayload
	if !httpx.DecodeJSON(w, r, &p) {
		return
	}
	k, err := h.store.GetAPIKey(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "key not found")
		return
	}
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	expiresAt, err := p.expiresTime()
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if p.Name != "" {
		k.Name = p.Name
	}
	if p.RequestLimit > 0 {
		k.RequestLimit = p.RequestLimit
	}
	enabled := k.Enabled
	if p.Enabled != nil {
		enabled = *p.Enabled
	}
	err = h.store.UpdateAPIKey(r.Context(), id, k.Name, k.RequestLimit, expiresAt, enabled)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// delete DELETE /api/keys/{id}
func (h keyAPI) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := h.store.DeleteAPIKey(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.Error(w, http.StatusNotFound, "key not found")
			return
		}
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// resetUsage POST /api/keys/{id}/reset-usage：把 used_count 清零。
func (h keyAPI) resetUsage(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	if err := h.store.SetAPIKeyUsedCount(r.Context(), id, 0); err != nil {
		if errors.Is(err, store.ErrNotFound) {
			httpx.Error(w, http.StatusNotFound, "key not found")
			return
		}
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}
