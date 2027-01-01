package handlers

import (
	"image"
	_ "image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestEnsurePreviewImageDownscales(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not available")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "contact-sheet.jpg")
	cmd := exec.Command("ffmpeg", "-v", "error", "-y",
		"-f", "lavfi", "-i", "testsrc=size=3200x2250:rate=1",
		"-frames:v", "1", "-q:v", "3", src)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make source image: %v %s", err, out)
	}
	preview := ensurePreviewImage(src)
	if preview == "" {
		t.Fatal("preview generation failed")
	}
	f, err := os.Open(preview)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Width > previewImageMaxWidth {
		t.Fatalf("preview width = %d, want <= %d", cfg.Width, previewImageMaxWidth)
	}
	// 第二次走缓存，返回同一路径。
	if again := ensurePreviewImage(src); again != preview {
		t.Fatalf("cached preview = %q, want %q", again, preview)
	}
	// 坏文件回退空串，调用方发原图。
	bad := filepath.Join(dir, "bad.jpg")
	if err := os.WriteFile(bad, []byte("\xff\xd8\xff"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := ensurePreviewImage(bad); got != "" {
		t.Fatalf("bad image preview = %q, want empty", got)
	}
}
