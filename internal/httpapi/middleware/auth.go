// Package middleware 提供日志和基础认证中间件。

package middleware

import (
	"crypto/subtle"
	"io"
	"log"
	"net/http"
	"time"

	"minfo/internal/config"
	"minfo/internal/httpapi/transport"
)

// Logging 记录每个 HTTP 请求的方法、路径、状态码和耗时，然后继续执行下一个 Handler。
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(recorder, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, recorder.status, time.Since(start))
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status      int
	wroteHeader bool
}

func (r *statusRecorder) WriteHeader(status int) {
	if r.wroteHeader {
		return
	}
	r.status = status
	r.wroteHeader = true
	r.ResponseWriter.WriteHeader(status)
}

func (r *statusRecorder) Write(data []byte) (int, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	return r.ResponseWriter.Write(data)
}

// ReadFrom 保留 ServeFile/ServeContent 的高效发送路径，同时记录隐含的 200。
func (r *statusRecorder) ReadFrom(reader io.Reader) (int64, error) {
	if !r.wroteHeader {
		r.WriteHeader(http.StatusOK)
	}
	if readerFrom, ok := r.ResponseWriter.(io.ReaderFrom); ok {
		return readerFrom.ReadFrom(reader)
	}
	return io.Copy(r.ResponseWriter, reader)
}

func (r *statusRecorder) Unwrap() http.ResponseWriter {
	return r.ResponseWriter
}

// Authenticate 在配置了 Web 基础认证后校验请求凭据；未配置密码时直接放行。
func Authenticate(next http.Handler) http.Handler {
	username := config.Getenv("WEB_USERNAME", "")
	password := config.Getenv("WEB_PASSWORD", "")
	if password == "" {
		return next
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user, pass, ok := r.BasicAuth()
		if !ok || !matchesCredential(password, pass) || (username != "" && !matchesCredential(username, user)) {
			w.Header().Set("WWW-Authenticate", "Basic realm=\"MinfoX\"")
			transport.WriteError(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r)
	})
}

// matchesCredential 会判断认证信息是否匹配当前校验规则。
func matchesCredential(expected, actual string) bool {
	return subtle.ConstantTimeCompare([]byte(expected), []byte(actual)) == 1
}
