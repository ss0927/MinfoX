package handlers

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"minfo/internal/screenshot"
)

func TestContactSheetJobAsyncLifecycle(t *testing.T) {
	old := generateContactSheet
	defer func() { generateContactSheet = old }()
	var gotOptions screenshot.ContactSheetOptions
	generateContactSheet = func(_ context.Context, _, outputDir string, options screenshot.ContactSheetOptions, _ screenshot.LogHandler) (string, int, error) {
		gotOptions = options
		path := filepath.Join(outputDir, "contact-sheet.jpg")
		if err := os.WriteFile(path, []byte("\xff\xd8\xff"), 0o644); err != nil {
			return "", 0, err
		}
		return path, 20, nil
	}

	dir := t.TempDir()
	t.Setenv("MEDIA_ROOTS", dir)
	movie := filepath.Join(dir, "movie.mkv")
	if err := os.WriteFile(movie, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}

	form := url.Values{
		"path":          {movie},
		"subtitle_mode": {"auto"},
		"hdr_processor": {"libplacebo"},
	}
	req := httptest.NewRequest(http.MethodPost, "/api/contact-sheet-jobs", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	ContactSheetJobsHandler(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("create status = %d, want 202; body=%s", rec.Code, rec.Body.String())
	}
	var created contactSheetJobResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatal(err)
	}
	if created.JobID == "" {
		t.Fatal("empty job id")
	}

	var job contactSheetJobResponse
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); {
		req = httptest.NewRequest(http.MethodGet, "/api/contact-sheet-jobs/"+created.JobID, nil)
		rec = httptest.NewRecorder()
		ContactSheetJobHandler(rec, req)
		if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
			t.Fatal(err)
		}
		if job.Status == "succeeded" || job.Status == "failed" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if job.Status != "succeeded" {
		t.Fatalf("status = %q error=%q", job.Status, job.Error)
	}
	if gotOptions.SubtitleMode != screenshot.SubtitleModeAuto {
		t.Fatalf("subtitle mode = %q, want auto (继承界面字幕设置)", gotOptions.SubtitleMode)
	}
	if job.DownloadURL == "" || job.PreviewURL == "" {
		t.Fatalf("empty download/preview url: %+v", job)
	}
	if job.FileSize != 3 {
		t.Fatalf("file size = %d, want 3", job.FileSize)
	}
	if job.Filename != "movie-contact-sheet.jpg" {
		t.Fatalf("filename = %q", job.Filename)
	}

	req = httptest.NewRequest(http.MethodGet, job.DownloadURL, nil)
	rec = httptest.NewRecorder()
	ContactSheetJobHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("download status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("content type = %q", ct)
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") {
		t.Fatalf("download disposition = %q", cd)
	}

	req = httptest.NewRequest(http.MethodGet, job.PreviewURL, nil)
	rec = httptest.NewRecorder()
	ContactSheetJobHandler(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("preview status = %d; body=%s", rec.Code, rec.Body.String())
	}
	if cd := rec.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "inline;") {
		t.Fatalf("preview disposition = %q", cd)
	}
}

func TestContactSheetJobRequestCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	job := &contactSheetJob{id: "x", status: "pending", logger: newInfoLogger(), cancel: cancel}
	job.requestCancel()
	if job.snapshot().Status != "canceling" {
		t.Fatalf("status = %q, want canceling", job.snapshot().Status)
	}
	if ctx.Err() == nil {
		t.Fatal("context not canceled")
	}
	// 取消后即使生成返回成功，也不能翻成 succeeded。
	job.finish("succeeded", "/tmp/x.jpg", "")
	if job.snapshot().Status != "canceled" {
		t.Fatalf("status = %q, want canceled", job.snapshot().Status)
	}
	// 终态不回退。
	job.requestCancel()
	job.finish("failed", "", "x")
	if job.snapshot().Status != "canceled" {
		t.Fatalf("terminal status changed to %q", job.snapshot().Status)
	}
}
