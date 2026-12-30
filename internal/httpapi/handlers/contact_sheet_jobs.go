package handlers

// 独立合图异步任务：生成可能超过反向代理（Cloudflare 约 100 秒）同步请求
// 超时，改为创建任务立即返回 202，前端轮询状态，成功后下载结果图。
// 字幕/HDR 按请求（继承界面设置）尝试，失败依次降级关字幕、关字幕+HDR 重试。

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"minfo/internal/config"
	"minfo/internal/httpapi/transport"
	"minfo/internal/screenshot"
)

const contactSheetJobTTL = 65 * time.Minute

type contactSheetJob struct {
	mu          sync.RWMutex
	id          string
	status      string // pending/running/succeeded/failed/canceled
	errMessage  string
	sheetPath   string
	fileSize    int64
	filename    string
	tmpDir      string
	createdAt   time.Time
	completedAt time.Time
	cancel      context.CancelFunc
}

var contactSheetJobs = struct {
	mu    sync.Mutex
	items map[string]*contactSheetJob
}{items: make(map[string]*contactSheetJob)}

type contactSheetJobResponse struct {
	OK          bool   `json:"ok"`
	JobID       string `json:"job_id,omitempty"`
	Status      string `json:"status,omitempty"`
	DownloadURL string `json:"download_url,omitempty"`
	PreviewURL  string `json:"preview_url,omitempty"`
	Filename    string `json:"filename,omitempty"`
	FileSize    int64  `json:"file_size,omitempty"`
	Error       string `json:"error,omitempty"`
}

func writeContactSheetJobResponse(w http.ResponseWriter, status int, payload contactSheetJobResponse) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (job *contactSheetJob) snapshot() contactSheetJobResponse {
	job.mu.RLock()
	defer job.mu.RUnlock()
	// 与其他异步任务一致：任务存在即 ok=true，失败由 status/error 表达，
	// 前端 waitForAsyncJob 统一处理终态。
	resp := contactSheetJobResponse{
		OK:       true,
		JobID:    job.id,
		Status:   job.status,
		Error:    job.errMessage,
		Filename: job.filename,
		FileSize: job.fileSize,
	}
	if job.status == "succeeded" {
		resp.DownloadURL = "/api/contact-sheet-jobs/" + job.id + "/download"
		resp.PreviewURL = "/api/contact-sheet-jobs/" + job.id + "/preview"
	}
	return resp
}

func pruneContactSheetJobs(now time.Time) {
	contactSheetJobs.mu.Lock()
	defer contactSheetJobs.mu.Unlock()
	for id, job := range contactSheetJobs.items {
		job.mu.RLock()
		expired := !job.completedAt.IsZero() && now.Sub(job.completedAt) > contactSheetJobTTL
		tmpDir := job.tmpDir
		job.mu.RUnlock()
		if expired {
			delete(contactSheetJobs.items, id)
			if tmpDir != "" {
				go os.RemoveAll(tmpDir)
			}
		}
	}
}

// parseContactSheetOptions 解析合图选项，字幕/HDR/SAR 继承界面设置（前端发送）。
func parseContactSheetOptions(r *http.Request) screenshot.ContactSheetOptions {
	return screenshot.ContactSheetOptions{
		Count:        clampFormInt(r.FormValue("count"), 20, 1, 40),
		Cols:         clampFormInt(r.FormValue("cols"), 4, 1, 10),
		ThumbWidth:   clampFormInt(r.FormValue("thumb_width"), 2560, 160, 3840),
		SubtitleMode: screenshot.NormalizeSubtitleMode(r.FormValue("subtitle_mode")),
		HDRProcessor: screenshot.NormalizeHDRProcessor(r.FormValue("hdr_processor")),
		SizeMode:     screenshot.NormalizeSizeMode(r.FormValue("size_mode")),
	}
}

// ContactSheetJobsHandler POST /api/contact-sheet-jobs：创建异步合图任务。
func ContactSheetJobsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeContactSheetJobResponse(w, http.StatusMethodNotAllowed, contactSheetJobResponse{Error: "method not allowed"})
		return
	}
	if err := transport.ParseForm(w, r); err != nil {
		writeContactSheetJobResponse(w, http.StatusBadRequest, contactSheetJobResponse{Error: err.Error()})
		return
	}
	defer transport.CleanupMultipart(r)

	inputPath, cleanup, err := transport.InputPath(r)
	if err != nil {
		writeContactSheetJobResponse(w, http.StatusBadRequest, contactSheetJobResponse{Error: err.Error()})
		return
	}
	options := parseContactSheetOptions(r)

	pruneContactSheetJobs(time.Now())
	jobID, err := buildScreenshotJobID()
	if err != nil {
		cleanup()
		writeContactSheetJobResponse(w, http.StatusInternalServerError, contactSheetJobResponse{Error: err.Error()})
		return
	}
	base := filepath.Base(inputPath)
	job := &contactSheetJob{
		id:        jobID,
		status:    "pending",
		filename:  strings.TrimSuffix(base, filepath.Ext(base)) + "-contact-sheet.jpg",
		createdAt: time.Now(),
	}
	contactSheetJobs.mu.Lock()
	contactSheetJobs.items[jobID] = job
	contactSheetJobs.mu.Unlock()

	go job.run(inputPath, cleanup, options)
	writeContactSheetJobResponse(w, http.StatusAccepted, job.snapshot())
}

func (job *contactSheetJob) run(inputPath string, cleanup func(), options screenshot.ContactSheetOptions) {
	defer cleanup()
	ctx, cancel := context.WithTimeout(context.Background(), config.RequestTimeout)
	job.mu.Lock()
	job.cancel = cancel
	job.mu.Unlock()
	defer cancel()

	// 与其他后台任务共用并发名额，满时 pending 排队而非 429。
	if !acquireJobSlot(ctx) {
		job.finish("canceled", "", "任务已取消")
		return
	}
	defer releaseJobSlot()

	job.mu.Lock()
	job.status = "running"
	job.mu.Unlock()

	tmpDir, err := os.MkdirTemp("", "minfo-contact-*")
	if err != nil {
		log.Printf("[contact-sheet] create temp dir failed error=%s", sanitizeContactSheetError(err.Error(), inputPath, ""))
		job.finish("failed", "", "合图生成失败: "+err.Error())
		return
	}
	job.mu.Lock()
	job.tmpDir = tmpDir
	job.mu.Unlock()

	sheetPath, err := generateContactSheetWithFallback(ctx, inputPath, tmpDir, options)
	if err != nil {
		if ctx.Err() != nil {
			job.finish("canceled", "", "任务已取消或超时")
			return
		}
		job.finish("failed", "", "合图生成失败: "+err.Error())
		return
	}
	job.finish("succeeded", sheetPath, "")
}

func (job *contactSheetJob) finish(status, sheetPath, errMessage string) {
	job.mu.Lock()
	defer job.mu.Unlock()
	job.status = status
	job.sheetPath = sheetPath
	job.fileSize = 0
	if sheetPath != "" {
		if info, err := os.Stat(sheetPath); err == nil {
			job.fileSize = info.Size()
		}
	}
	job.errMessage = errMessage
	job.completedAt = time.Now()
}

// ContactSheetJobHandler GET /api/contact-sheet-jobs/{id} 查询状态；
// GET .../{id}/download 下载结果；DELETE 取消。
func ContactSheetJobHandler(w http.ResponseWriter, r *http.Request) {
	rest := strings.Trim(strings.TrimPrefix(r.URL.Path, "/api/contact-sheet-jobs/"), "/")
	parts := strings.Split(rest, "/")
	jobID := parts[0]
	pruneContactSheetJobs(time.Now())
	contactSheetJobs.mu.Lock()
	job, ok := contactSheetJobs.items[jobID]
	contactSheetJobs.mu.Unlock()
	if !ok || jobID == "" {
		writeContactSheetJobResponse(w, http.StatusNotFound, contactSheetJobResponse{Error: "job not found"})
		return
	}

	if len(parts) == 2 && (parts[1] == "download" || parts[1] == "preview") {
		if r.Method != http.MethodGet {
			writeContactSheetJobResponse(w, http.StatusMethodNotAllowed, contactSheetJobResponse{Error: "method not allowed"})
			return
		}
		job.mu.RLock()
		status, sheetPath, filename := job.status, job.sheetPath, job.filename
		job.mu.RUnlock()
		if status != "succeeded" || sheetPath == "" {
			writeContactSheetJobResponse(w, http.StatusConflict, contactSheetJobResponse{Error: "合图尚未生成完成"})
			return
		}
		w.Header().Set("Content-Type", "image/jpeg")
		// preview 用 inline 供页面 <img> 直接显示，download 用 attachment 保存文件。
		disposition := "attachment"
		if parts[1] == "preview" {
			disposition = "inline"
		}
		w.Header().Set("Content-Disposition",
			fmt.Sprintf("%s; filename*=UTF-8''%s", disposition, urlPathEscape(filename)))
		http.ServeFile(w, r, sheetPath)
		return
	}

	switch r.Method {
	case http.MethodGet:
		writeContactSheetJobResponse(w, http.StatusOK, job.snapshot())
	case http.MethodDelete:
		job.mu.RLock()
		cancel := job.cancel
		job.mu.RUnlock()
		if cancel != nil {
			cancel()
		}
		writeContactSheetJobResponse(w, http.StatusOK, job.snapshot())
	default:
		writeContactSheetJobResponse(w, http.StatusMethodNotAllowed, contactSheetJobResponse{Error: "method not allowed"})
	}
}
