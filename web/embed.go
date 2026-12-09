package web

import (
	"embed"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/go-chi/chi/v5"
)

//go:embed all:dist
var content embed.FS

// 前端构建产物目录；embed 在编译期已校验 dist 存在
var distFS = mustSub(content, "dist")

func mustSub(f embed.FS, dir string) fs.FS {
	sub, err := fs.Sub(f, dir)
	if err != nil {
		panic(err) // 仅启动期（init）可能触发，请求路径不会走到
	}
	return sub
}

var indexHTML = mustReadIndex(distFS)

// mustReadIndex 与 mustSub 一致：构建产物缺失属于启动期错误，直接 fail-fast，
// 不能静默返回空页面。
func mustReadIndex(f fs.FS) []byte {
	b, err := fs.ReadFile(f, "index.html")
	if err != nil {
		panic(fmt.Errorf("web: read embedded index.html: %w", err))
	}
	return b
}

func serveIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Write(indexHTML)
}

func RegisterRoutes(r chi.Router) {
	assets := http.FileServer(http.FS(distFS))
	r.Get("/favicon.svg", assets.ServeHTTP)
	r.Get("/assets/*", assets.ServeHTTP)
	// 只有两个入口渲染 SPA；根路径与其余未命中的 GET 一律 404，
	// 避免任意路径都 fallback 到查询页。
	r.Get("/admin", serveIndex)
	r.Get("/user-query", serveIndex)
}
