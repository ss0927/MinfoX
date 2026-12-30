package handlers

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"minfo/internal/screenshot"
)

func TestGenerateContactSheetWithFallbackDisablesSubtitleThenHDR(t *testing.T) {
	old := generateContactSheet
	defer func() { generateContactSheet = old }()

	var attempts []screenshot.ContactSheetOptions
	generateContactSheet = func(_ context.Context, _, outputDir string, options screenshot.ContactSheetOptions, onLog screenshot.LogHandler) (string, int, error) {
		attempts = append(attempts, options)
		if onLog != nil {
			onLog("ffmpeg failed for /private/media/movie.mkv")
		}
		if len(attempts) < 3 {
			return "", 0, errors.New("engine failed")
		}
		return filepath.Join(outputDir, "contact-sheet.jpg"), 20, nil
	}

	path, err := generateContactSheetWithFallback(context.Background(), "/private/media/movie.mkv", t.TempDir(), screenshot.ContactSheetOptions{
		SubtitleMode: screenshot.SubtitleModeAuto,
		HDRProcessor: screenshot.HDRProcessorLibplacebo,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(path, "contact-sheet.jpg") {
		t.Fatalf("path = %q", path)
	}
	// 降级顺序：原设置 → 关字幕 → 关字幕+HDR。
	want := []screenshot.ContactSheetOptions{
		{SubtitleMode: screenshot.SubtitleModeAuto, HDRProcessor: screenshot.HDRProcessorLibplacebo},
		{SubtitleMode: screenshot.SubtitleModeOff, HDRProcessor: screenshot.HDRProcessorLibplacebo},
		{SubtitleMode: screenshot.SubtitleModeOff, HDRProcessor: screenshot.HDRProcessorOff},
	}
	if len(attempts) != len(want) {
		t.Fatalf("attempts = %#v, want %#v", attempts, want)
	}
	for i := range want {
		if attempts[i] != want[i] {
			t.Fatalf("attempt %d = %#v, want %#v", i, attempts[i], want[i])
		}
	}
}

func TestGenerateContactSheetWithFallbackDoesNotRetryCancelledContext(t *testing.T) {
	old := generateContactSheet
	defer func() { generateContactSheet = old }()

	ctx, cancel := context.WithCancel(context.Background())
	calls := 0
	generateContactSheet = func(_ context.Context, _, _ string, _ screenshot.ContactSheetOptions, _ screenshot.LogHandler) (string, int, error) {
		calls++
		cancel()
		return "", 0, context.Canceled
	}

	_, err := generateContactSheetWithFallback(ctx, "/media/movie.mkv", t.TempDir(), screenshot.ContactSheetOptions{
		SubtitleMode: screenshot.SubtitleModeAuto,
		HDRProcessor: screenshot.HDRProcessorLibplacebo,
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if calls != 1 {
		t.Fatalf("calls = %d, want 1", calls)
	}
}

func TestSanitizeContactSheetErrorRemovesFullPaths(t *testing.T) {
	got := sanitizeContactSheetError(
		"ffmpeg /private/media/movie.mkv failed; stderr tail: Invalid data found when processing input",
		"/private/media/movie.mkv",
		"/tmp/minfo-contact-123",
	)
	if strings.Contains(got, "/private/media") || strings.Contains(got, "movie.mkv") {
		t.Fatalf("sanitized error leaked path: %q", got)
	}
	if !strings.Contains(got, "Invalid data") {
		t.Fatalf("sanitized error lost detail: %q", got)
	}
}
