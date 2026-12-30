package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"testing/fstest"
)

func TestStaticAssetCacheHeaders(t *testing.T) {
	assets := fstest.MapFS{
		"index.html":          {Data: []byte("<html></html>")},
		"assets/index-abc.js": {Data: []byte("console.log(1)")},
	}
	handler := staticAssetHandler(assets)

	for _, tc := range []struct {
		path string
		want string
	}{
		{"/", "no-cache"},
		{"/index.html", "no-cache"},
		{"/assets/index-abc.js", "public, max-age=31536000, immutable"},
	} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tc.path, nil))
		// FileServer 会把 /index.html 重定向到 ./，两种状态都应带缓存头。
		if rec.Code != http.StatusOK && rec.Code != http.StatusMovedPermanently {
			t.Fatalf("GET %s status = %d, want 200/301", tc.path, rec.Code)
		}
		if got := rec.Header().Get("Cache-Control"); got != tc.want {
			t.Fatalf("GET %s Cache-Control = %q, want %q", tc.path, got, tc.want)
		}
	}
}
