// Package handlers 提供缩略图合图（contact sheet）生成接口。
// 独立合图与截图附带合图共用 screenshot.GenerateContactSheet 引擎入口，
// HDR 色调映射、字幕与 SAR 行为与普通截图一致；同步执行同样占用
// job_limit.go 的全局并发名额，名额已满时立即返回 429，不在 HTTP 层排队堆积。

package handlers

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"minfo/internal/config"
	"minfo/internal/httpapi/transport"
	"minfo/internal/screenshot"
)

// ContactSheetHandler 处理 POST /api/contact-sheet：
// 表单参数 path（必填）、count（默认 20，1-40）、cols（默认 4，1-10）、
// thumb_width（默认 2560，160-3840），以及与截图接口相同的
// subtitle_mode / hdr_processor / size_mode（缺省分别为 auto / libplacebo / auto）。
// 返回 image/jpeg 合图。
func ContactSheetHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		transport.WriteError(w, http.StatusMethodNotAllowed, "method not allowed")
		return
	}
	// 先做有界请求解析（MaxBytesReader 限制请求体，含 multipart 上传）
	// 与输入校验，再获取并发名额，避免慢速/超大上传或无效路径长期占名额。
	if err := transport.ParseForm(w, r); err != nil {
		transport.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer transport.CleanupMultipart(r)

	inputPath, cleanup, err := transport.InputPath(r)
	if err != nil {
		transport.WriteError(w, http.StatusBadRequest, err.Error())
		return
	}
	defer cleanup()

	options := screenshot.ContactSheetOptions{
		Count:        clampFormInt(r.FormValue("count"), 20, 1, 40),
		Cols:         clampFormInt(r.FormValue("cols"), 4, 1, 10),
		ThumbWidth:   clampFormInt(r.FormValue("thumb_width"), 2560, 160, 3840),
		SubtitleMode: screenshot.NormalizeSubtitleMode(r.FormValue("subtitle_mode")),
		HDRProcessor: screenshot.NormalizeHDRProcessor(r.FormValue("hdr_processor")),
		SizeMode:     screenshot.NormalizeSizeMode(r.FormValue("size_mode")),
	}

	if !tryAcquireJobSlot() {
		transport.WriteError(w, http.StatusTooManyRequests, "已有任务正在运行，请稍后再试")
		return
	}
	defer releaseJobSlot()

	ctx, cancel := context.WithTimeout(r.Context(), config.RequestTimeout)
	defer cancel()

	tmpDir, err := os.MkdirTemp("", "minfo-contact-*")
	if err != nil {
		log.Printf("[contact-sheet] create temp dir failed error=%s", sanitizeContactSheetError(err.Error(), inputPath, ""))
		transport.WriteError(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer os.RemoveAll(tmpDir)

	sheetPath, err := generateContactSheetWithFallback(ctx, inputPath, tmpDir, options)
	if err != nil {
		transport.WriteError(w, http.StatusInternalServerError, "合图生成失败: "+err.Error())
		return
	}

	base := filepath.Base(inputPath)
	name := strings.TrimSuffix(base, filepath.Ext(base)) + "-contact-sheet.jpg"
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Content-Disposition",
		fmt.Sprintf("attachment; filename*=UTF-8''%s", urlPathEscape(name)))
	http.ServeFile(w, r, sheetPath)
}

func clampFormInt(value string, def, min, max int) int {
	n, err := strconv.Atoi(strings.TrimSpace(value))
	if err != nil {
		return def
	}
	if n < min {
		return min
	}
	if n > max {
		return max
	}
	return n
}

func urlPathEscape(s string) string {
	var b strings.Builder
	for _, c := range []byte(s) {
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '-' || c == '_' || c == '.' || c == '~' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}
