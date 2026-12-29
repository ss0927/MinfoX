package handlers

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"minfo/internal/config"
)

func TestTryAcquireJobSlotFullAndRelease(t *testing.T) {
	acquired := 0
	for tryAcquireJobSlot() {
		acquired++
		if acquired > maxConcurrentJobs {
			t.Fatalf("acquired more than %d slots", maxConcurrentJobs)
		}
	}
	if acquired != maxConcurrentJobs {
		t.Fatalf("acquired %d slots, want %d", acquired, maxConcurrentJobs)
	}
	releaseJobSlot()
	if !tryAcquireJobSlot() {
		t.Fatal("slot not reusable after release")
	}
	for i := 0; i < acquired; i++ {
		releaseJobSlot()
	}
}

func TestContactSheetHandlerReturns429WhenSlotsFull(t *testing.T) {
	for i := 0; i < maxConcurrentJobs; i++ {
		if !tryAcquireJobSlot() {
			t.Fatal("could not fill job slots")
		}
	}
	defer func() {
		for i := 0; i < maxConcurrentJobs; i++ {
			releaseJobSlot()
		}
	}()

	dir := t.TempDir()
	t.Setenv("MEDIA_ROOTS", dir)
	movie := filepath.Join(dir, "movie.mkv")
	if err := os.WriteFile(movie, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/contact-sheet",
		strings.NewReader("path="+url.QueryEscape(movie)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	ContactSheetHandler(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429; body=%s", rec.Code, rec.Body.String())
	}
}

// assertSlotAvailable 确认名额未泄漏：能获取且随即归还。
func assertSlotAvailable(t *testing.T) {
	t.Helper()
	if !tryAcquireJobSlot() {
		t.Fatal("job slot leaked")
	}
	releaseJobSlot()
}

func TestContactSheetHandlerOversizedBodyRejectedWithoutSlot(t *testing.T) {
	old := config.MaxUploadBytes
	config.MaxUploadBytes = 1024
	defer func() { config.MaxUploadBytes = old }()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile("file", "movie.mkv")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write(make([]byte, 4096)); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/contact-sheet", &body)
	req.Header.Set("Content-Type", writer.FormDataContentType())
	rec := httptest.NewRecorder()
	ContactSheetHandler(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	assertSlotAvailable(t)
}

func TestContactSheetHandlerInvalidPathWithoutSlot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MEDIA_ROOTS", dir)
	req := httptest.NewRequest(http.MethodPost, "/api/contact-sheet",
		strings.NewReader("path="+url.QueryEscape(filepath.Join(dir, "missing.mkv"))))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	ContactSheetHandler(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400; body=%s", rec.Code, rec.Body.String())
	}
	assertSlotAvailable(t)
}

func TestContactSheetHandlerFailureReleasesSlot(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("MEDIA_ROOTS", dir)
	movie := filepath.Join(dir, "movie.mkv")
	if err := os.WriteFile(movie, []byte("not a video"), 0o644); err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/contact-sheet",
		strings.NewReader("path="+url.QueryEscape(movie)))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	ContactSheetHandler(rec, req)
	if rec.Code == http.StatusOK {
		t.Fatalf("expected generation failure, got 200")
	}
	assertSlotAvailable(t)
}
