package admin

import (
	"errors"
	"net/http"
	"strings"

	"llmrelay/internal/httpx"
	"llmrelay/internal/store"
)

type keyTemplateAPI struct{ store *store.Store }

// list GET /api/key-templates
func (h keyTemplateAPI) list(w http.ResponseWriter, r *http.Request) {
	templates, err := h.store.ListKeyTemplates(r.Context())
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	out := make([]keyTemplateView, 0, len(templates))
	for i := range templates {
		out = append(out, toKeyTemplateView(&templates[i]))
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"data": out})
}

// create POST /api/key-templates
func (h keyTemplateAPI) create(w http.ResponseWriter, r *http.Request) {
	var p keyTemplatePayload
	if !httpx.DecodeJSON(w, r, &p) {
		return
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		httpx.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	t, err := h.store.CreateKeyTemplate(r.Context(), name, p.RequestLimit, p.TTLSeconds)
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, toKeyTemplateView(t))
}

// update PUT /api/key-templates/{id}
func (h keyTemplateAPI) update(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	var p keyTemplatePayload
	if !httpx.DecodeJSON(w, r, &p) {
		return
	}
	name := strings.TrimSpace(p.Name)
	if name == "" {
		httpx.Error(w, http.StatusBadRequest, "name is required")
		return
	}
	err := h.store.UpdateKeyTemplate(r.Context(), id, name, p.RequestLimit, p.TTLSeconds)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "template not found")
		return
	}
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// delete DELETE /api/key-templates/{id}
func (h keyTemplateAPI) delete(w http.ResponseWriter, r *http.Request) {
	id, ok := parseID(r)
	if !ok {
		httpx.Error(w, http.StatusBadRequest, "invalid id")
		return
	}
	err := h.store.DeleteKeyTemplate(r.Context(), id)
	if errors.Is(err, store.ErrNotFound) {
		httpx.Error(w, http.StatusNotFound, "template not found")
		return
	}
	if err != nil {
		httpx.InternalError(w, err)
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"ok": true})
}
