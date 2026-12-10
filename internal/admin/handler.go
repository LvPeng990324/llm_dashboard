package admin

import (
	"github.com/go-chi/chi/v5"

	"llmrelay/internal/auth"
	"llmrelay/internal/store"
)

// Handler 是管理端路由的组合根。
type Handler struct {
	auth      authAPI
	keys      keyAPI
	templates keyTemplateAPI
	channels  channelAPI
}

func New(st *store.Store, ss *auth.SessionStore, adminPassword string) *Handler {
	return &Handler{
		auth:      authAPI{sessions: ss, adminPassword: adminPassword},
		keys:      keyAPI{store: st},
		templates: keyTemplateAPI{store: st},
		channels:  channelAPI{store: st},
	}
}

// RegisterRoutes 注册 /api 下的管理端路由；登录类接口与用户查询接口免鉴权，其余需 session。
func (h *Handler) RegisterRoutes(r chi.Router) {
	// 绑定 chi 的 URL 参数读取（放在这里保证在使用前完成初始化）
	chiURLParam = chi.URLParam
	r.Route("/api", func(r chi.Router) {
		r.Post("/login", h.auth.login)
		r.Get("/public/query", h.queryByKey)
		r.Group(func(r chi.Router) {
			r.Use(auth.RequireSession(h.auth.sessions))
			r.Post("/logout", h.auth.logout)
			r.Get("/me", h.auth.me)
			r.Route("/keys", func(r chi.Router) {
				r.Get("/", h.keys.list)
				r.Post("/", h.keys.create)
				r.Get("/{id}", h.keys.get)
				r.Put("/{id}", h.keys.update)
				r.Delete("/{id}", h.keys.delete)
				r.Post("/{id}/reset-usage", h.keys.resetUsage)
			})
			r.Route("/key-templates", func(r chi.Router) {
				r.Get("/", h.templates.list)
				r.Post("/", h.templates.create)
				r.Put("/{id}", h.templates.update)
				r.Delete("/{id}", h.templates.delete)
			})
			r.Route("/channels", func(r chi.Router) {
				r.Get("/", h.channels.list)
				r.Post("/", h.channels.create)
				r.Put("/{id}", h.channels.update)
				r.Delete("/{id}", h.channels.delete)
				r.Put("/{id}/models", h.channels.setModels)
			})
		})
	})
}
