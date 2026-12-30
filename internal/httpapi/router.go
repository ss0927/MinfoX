// Package httpapi 负责组装 API 路由和静态资源服务。

package httpapi

import (
	"io/fs"
	"net/http"
	"strings"

	"minfo/internal/httpapi/handlers"
	"minfo/internal/httpapi/middleware"
)

// NewHandler 组装 API 路由、静态文件服务和鉴权中间件，返回应用的统一入口 Handler。
func NewHandler(assets fs.FS) http.Handler {
	handlers.StartScreenshotResultCleanup()
	mux := http.NewServeMux()
	mux.Handle("/", staticAssetHandler(assets))
	mux.HandleFunc("/api/mediainfo", handlers.MediaInfoHandler())
	mux.HandleFunc("/api/bdinfo", handlers.BDInfoHandler())
	mux.HandleFunc("/api/info-jobs", handlers.InfoJobsHandler)
	mux.HandleFunc("/api/info-jobs/", handlers.InfoJobHandler)
	mux.HandleFunc("/api/screenshot-jobs", handlers.ScreenshotJobsHandler)
	mux.HandleFunc("/api/screenshot-jobs/", handlers.ScreenshotJobHandler)
	mux.HandleFunc("/api/screenshots", handlers.ScreenshotsHandler)
	mux.HandleFunc("/api/screenshot-original", handlers.ScreenshotOriginalHandler)
	mux.HandleFunc("/api/torrent-jobs", handlers.TorrentJobsHandler)
	mux.HandleFunc("/api/torrent-jobs/", handlers.TorrentJobHandler)
	mux.HandleFunc("/api/path", handlers.PathSuggestHandler)
	mux.HandleFunc("/api/contact-sheet", handlers.ContactSheetHandler)
	mux.HandleFunc("/api/contact-sheet-jobs", handlers.ContactSheetJobsHandler)
	mux.HandleFunc("/api/contact-sheet-jobs/", handlers.ContactSheetJobHandler)
	return middleware.Logging(middleware.Authenticate(mux))
}

// staticAssetHandler 服务嵌入的前端资源。index.html 必须每次向服务器确认，
// 否则浏览器/反向代理缓存旧入口会一直加载旧版 JS（旧前端没有任务恢复逻辑，
// 刷新也拿不到新版）；assets 下是带内容哈希的文件名，可长期缓存。
func staticAssetHandler(assets fs.FS) http.Handler {
	fileServer := http.FileServer(http.FS(assets))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		fileServer.ServeHTTP(w, r)
	})
}
