package media

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func writeTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestResolveInputPathWithinRoots(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "movie.mkv")
	writeTestFile(t, inside)

	got, cleanup, err := resolveInputPath(context.Background(), []string{root}, inside)
	defer cleanup()
	if err != nil {
		t.Fatalf("inside path rejected: %v", err)
	}
	want, _ := filepath.EvalSymlinks(inside)
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestResolveInputPathRejectsOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.mkv")
	writeTestFile(t, outside)

	if _, cleanup, err := resolveInputPath(context.Background(), []string{root}, outside); err == nil {
		cleanup()
		t.Fatal("outside absolute path accepted")
	}
}

func TestResolveInputPathRejectsDotDotEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "media")
	outside := filepath.Join(base, "secret.mkv")
	writeTestFile(t, outside)
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}

	escape := filepath.Join(root, "..", "secret.mkv")
	if _, cleanup, err := resolveInputPath(context.Background(), []string{root}, escape); err == nil {
		cleanup()
		t.Fatal(".. escape path accepted")
	}
}

func TestResolveInputPathRejectsSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.mkv")
	writeTestFile(t, outside)
	link := filepath.Join(root, "link.mkv")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlink not supported in this environment: %v", err)
	}

	if _, cleanup, err := resolveInputPath(context.Background(), []string{root}, link); err == nil {
		cleanup()
		t.Fatal("symlink escape path accepted")
	}
}

func TestResolveInputPathMultipleRoots(t *testing.T) {
	rootA := t.TempDir()
	rootB := t.TempDir()
	inside := filepath.Join(rootB, "movie.mkv")
	writeTestFile(t, inside)

	got, cleanup, err := resolveInputPath(context.Background(), []string{rootA, rootB}, inside)
	defer cleanup()
	if err != nil {
		t.Fatalf("second root path rejected: %v", err)
	}
	want, _ := filepath.EvalSymlinks(inside)
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestResolveInputPathRejectsISOOutsideRoot(t *testing.T) {
	root := t.TempDir()
	outsideISO := filepath.Join(t.TempDir(), "disc.iso")
	writeTestFile(t, outsideISO)

	input := "ISO:" + outsideISO + "!/BDMV"
	if _, cleanup, err := resolveInputPath(context.Background(), []string{root}, input); err == nil {
		cleanup()
		t.Fatal("ISO path outside root accepted")
	}
}

func TestResolveInputPathRelativeSingleRoot(t *testing.T) {
	root := t.TempDir()
	inside := filepath.Join(root, "movie.mkv")
	writeTestFile(t, inside)

	got, cleanup, err := resolveInputPath(context.Background(), []string{root}, "movie.mkv")
	defer cleanup()
	if err != nil {
		t.Fatalf("relative path rejected: %v", err)
	}
	want, _ := filepath.EvalSymlinks(inside)
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}

	if _, cleanup, err := resolveInputPath(context.Background(), []string{root}, "../secret.mkv"); err == nil {
		cleanup()
		t.Fatal("relative .. escape accepted")
	}
}
