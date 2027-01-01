package screenshot

import (
	"context"
	"os"
	"path/filepath"
	"strings"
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
	if got.Count != 20 || got.Cols != 10 || got.ThumbWidth != 3840 {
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

func TestContactTileFilterHasWhiteGaps(t *testing.T) {
	got := contactTileFilter(4, 8)
	want := "tile=4x8:padding=20:margin=20:color=white,format=yuvj444p"
	if got != want {
		t.Fatalf("tile filter = %q, want %q", got, want)
	}
}

func TestContactFrameTimestampLabel(t *testing.T) {
	cases := map[string]string{
		"/tmp/worker-0/01h02m03s.jpg":   "01:02:03",
		"/tmp/worker-1/00h05m03s-2.jpg": "00:05:03",
		"/tmp/frame.jpg":                "",
		"/tmp/01h99m03s.jpg":            "",
	}
	for in, want := range cases {
		if got := contactFrameTimestampLabel(in); got != want {
			t.Fatalf("label(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestContactScaleFilterDrawsTimestamp(t *testing.T) {
	got := contactScaleFilter(2560, "01:02:03")
	for _, want := range []string{"scale=min(2560\\,iw)", "drawtext=", `text='01\:02\:03'`, "fontsize=64", "x=w-tw-32", "y=h-th-32"} {
		if !strings.Contains(got, want) {
			t.Fatalf("scale filter %q missing %q", got, want)
		}
	}
	if plain := contactScaleFilter(2560, ""); strings.Contains(plain, "drawtext") {
		t.Fatalf("empty label should not draw: %q", plain)
	}
}
