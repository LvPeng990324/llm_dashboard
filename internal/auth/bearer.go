package auth

import (
	"context"
	"net/http"
	"strings"

	"llmrelay/internal/httpx"
	"llmrelay/internal/store"
)

type ctxKey int

const tokenCtxKey ctxKey = 0

// Bearer 校验 Authorization: Bearer <api_key> 并把 key 放进 context。
func Bearer(st *store.Store) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := r.Header.Get("Authorization")
			if !strings.HasPrefix(h, "Bearer ") {
				httpx.OpenAIError(w, http.StatusUnauthorized, "missing bearer token")
				return
			}
			tok, err := st.FindAPIKeyByValue(r.Context(), strings.TrimPrefix(h, "Bearer "))
			if err == store.ErrNotFound {
				httpx.OpenAIError(w, http.StatusUnauthorized, "invalid token")
				return
			}
			if err != nil {
				httpx.InternalOpenAIError(w, err)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), tokenCtxKey, tok)))
		})
	}
}

func KeyFrom(ctx context.Context) *store.APIKey {
	k, _ := ctx.Value(tokenCtxKey).(*store.APIKey)
	return k
}
