package screenshot

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestContactSheetOptionsNormalizedDefaults(t *testing.T) {
	got := ContactSheetOptions{}.normalized()
	if got.Count != 20 || got.Cols != 4 || got.ThumbWidth != 2560 {
		t.Fatalf("defaults = %+v", got)
	}
	if got.SubtitleMode != SubtitleModeAuto || got.HDRProcessor != HDRProcessorLibplacebo || got.SizeMode != SizeModeAuto {
		t.Fatalf("option defaults = %+v", got)
	}
}

func TestContactSheetOptionsNormalizedClamps(t *testing.T) {
	got := ContactSheetOptions{
		Count: 100, Cols: 99, ThumbWidth: 99999,
		SubtitleMode: "off", HDRProcessor: "zscale", SizeMode: "original",
	}.normalized()
	if got.Count != 40 || got.Cols != 10 || got.ThumbWidth != 3840 {
		t.Fatalf("clamped = %+v", got)
	}
	if got.SubtitleMode != SubtitleModeOff || got.HDRProcessor != HDRProcessorZscale || got.SizeMode != SizeModeOriginal {
		t.Fatalf("options = %+v", got)
	}
}

func TestGenerateContactSheetCancelledContextCleansTemp(t *testing.T) {
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := GenerateContactSheet(ctx, filepath.Join(dir, "missing.mkv"), dir, ContactSheetOptions{}, nil); err == nil {
		t.Fatal("expected error for missing input with cancelled context")
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("temp leftovers after failure: %v", entries)
	}
}
