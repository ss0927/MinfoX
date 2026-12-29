package media

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// setupBoundaryRoots 建媒体根与根外目录，并把 MEDIA_ROOTS 指向媒体根。
func setupBoundaryRoots(t *testing.T) (root, outside string) {
	t.Helper()
	root = t.TempDir()
	outside = t.TempDir()
	t.Setenv("MEDIA_ROOTS", root)
	return root, outside
}

func symlinkOrSkip(t *testing.T, oldname, newname string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(newname), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(oldname, newname); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
}

func TestResolveScreenshotSourceRejectsSymlinkEscapeInDir(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	secret := filepath.Join(outside, "secret.mkv")
	writeTestFile(t, secret)
	dir := filepath.Join(root, "movie")
	symlinkOrSkip(t, secret, filepath.Join(dir, "movie.mkv"))

	_, cleanup, err := ResolveScreenshotSource(context.Background(), dir)
	defer cleanup()
	if err == nil {
		t.Fatal("expected symlink escape to be rejected")
	}
	if !strings.Contains(err.Error(), "outside") {
		t.Fatalf("error = %v, want outside-boundary error", err)
	}
}

func TestResolveScreenshotSourceNormalFileInDir(t *testing.T) {
	root, _ := setupBoundaryRoots(t)
	dir := filepath.Join(root, "movie")
	writeTestFile(t, filepath.Join(dir, "movie.mkv"))

	got, cleanup, err := ResolveScreenshotSource(context.Background(), dir)
	defer cleanup()
	if err != nil {
		t.Fatalf("normal file rejected: %v", err)
	}
	want, _ := filepath.EvalSymlinks(filepath.Join(dir, "movie.mkv"))
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestResolveScreenshotSourceRejectsSymlinkISOInDir(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	secret := filepath.Join(outside, "secret.iso")
	writeTestFile(t, secret)
	dir := filepath.Join(root, "disc")
	symlinkOrSkip(t, secret, filepath.Join(dir, "disc.iso"))

	_, cleanup, err := ResolveScreenshotSource(context.Background(), dir)
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("error = %v, want outside-boundary error before mount", err)
	}
}

func TestResolveMediaInfoCandidatesRejectsSymlinkEscape(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	secret := filepath.Join(outside, "secret.mkv")
	writeTestFile(t, secret)
	dir := filepath.Join(root, "movie")
	symlinkOrSkip(t, secret, filepath.Join(dir, "movie.mkv"))

	got, cleanup, err := ResolveMediaInfoCandidates(context.Background(), dir, MediaInfoCandidateLimit)
	defer cleanup()
	if err == nil {
		t.Fatalf("expected rejection, got candidates %v", got)
	}
}

func TestResolveMediaInfoCandidatesFiltersSymlinkEscape(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	secret := filepath.Join(outside, "secret.mkv")
	writeTestFile(t, secret)
	dir := filepath.Join(root, "movie")
	writeTestFile(t, filepath.Join(dir, "real.mkv"))
	symlinkOrSkip(t, secret, filepath.Join(dir, "link.mkv"))

	got, cleanup, err := ResolveMediaInfoCandidates(context.Background(), dir, MediaInfoCandidateLimit)
	defer cleanup()
	if err != nil {
		t.Fatalf("candidates error: %v", err)
	}
	if len(got) != 1 || filepath.Base(got[0]) != "real.mkv" {
		t.Fatalf("candidates = %v, want only real.mkv", got)
	}
}

func TestResolveBDInfoSourceRejectsSymlinkM2TS(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	secret := filepath.Join(outside, "00001.m2ts")
	writeTestFile(t, secret)
	dir := filepath.Join(root, "disc")
	symlinkOrSkip(t, secret, filepath.Join(dir, "BDMV", "STREAM", "00001.m2ts"))

	_, cleanup, err := ResolveBDInfoSource(context.Background(), dir)
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("error = %v, want outside-boundary error", err)
	}
}

func TestResolveBDInfoSourceRejectsSymlinkBDMVDir(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	writeTestFile(t, filepath.Join(outside, "BDMV", "STREAM", "00001.m2ts"))
	dir := filepath.Join(root, "disc")
	symlinkOrSkip(t, filepath.Join(outside, "BDMV"), filepath.Join(dir, "BDMV"))

	_, cleanup, err := ResolveBDInfoSource(context.Background(), dir)
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("error = %v, want outside-boundary error", err)
	}
}

func TestResolveBDInfoSourceNormalRoot(t *testing.T) {
	root, _ := setupBoundaryRoots(t)
	dir := filepath.Join(root, "disc")
	writeTestFile(t, filepath.Join(dir, "BDMV", "STREAM", "00001.m2ts"))

	source, cleanup, err := ResolveBDInfoSource(context.Background(), dir)
	defer cleanup()
	if err != nil {
		t.Fatalf("normal BDInfo root rejected: %v", err)
	}
	want, _ := filepath.EvalSymlinks(dir)
	if source.Path != want {
		t.Fatalf("source.Path = %q, want %q", source.Path, want)
	}
}

func TestResolveDVDMediaInfoSourceRejectsSymlinkVOB(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	secret := filepath.Join(outside, "VTS_01_1.VOB")
	writeTestFile(t, secret)
	dir := filepath.Join(root, "dvd")
	symlinkOrSkip(t, secret, filepath.Join(dir, "VIDEO_TS", "VTS_01_1.VOB"))

	_, cleanup, err := ResolveDVDMediaInfoSource(context.Background(), dir)
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("error = %v, want outside-boundary error", err)
	}
}

func TestResolveScreenshotSourceRejectsSymlinkM2TSInBDMV(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	secret := filepath.Join(outside, "00001.m2ts")
	writeTestFile(t, secret)
	dir := filepath.Join(root, "disc")
	symlinkOrSkip(t, secret, filepath.Join(dir, "BDMV", "STREAM", "00001.m2ts"))

	_, cleanup, err := ResolveScreenshotSource(context.Background(), dir)
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("error = %v, want outside-boundary error", err)
	}
}

// 嵌套目录符号链接：BDMV/STREAM 指向根内 shared 目录，
// shared 内又有符号链接指向根外。WalkDir 不跟随目录链接，
// 整树校验必须主动进入链接目标继续查，否则 BDInfo 会沿链接读到根外。
func TestResolveBDInfoSourceRejectsNestedDirSymlinkEscape(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	secret := filepath.Join(outside, "secret.m2ts")
	writeTestFile(t, secret)
	shared := filepath.Join(root, "shared")
	symlinkOrSkip(t, secret, filepath.Join(shared, "00001.m2ts"))
	dir := filepath.Join(root, "disc")
	symlinkOrSkip(t, shared, filepath.Join(dir, "BDMV", "STREAM"))

	_, cleanup, err := ResolveBDInfoSource(context.Background(), dir)
	defer cleanup()
	if err == nil || !strings.Contains(err.Error(), "outside") {
		t.Fatalf("error = %v, want outside-boundary error for nested symlink escape", err)
	}
}

func TestValidateTreeNestedDirSymlinkWithinRootPasses(t *testing.T) {
	root, _ := setupBoundaryRoots(t)
	shared := filepath.Join(root, "shared")
	writeTestFile(t, filepath.Join(shared, "00001.m2ts"))
	dir := filepath.Join(root, "disc")
	symlinkOrSkip(t, shared, filepath.Join(dir, "BDMV", "STREAM"))

	if _, err := validateTreeWithinBoundary(dir, filepath.Join(dir, "BDMV")); err != nil {
		t.Fatalf("legal in-root dir symlink rejected: %v", err)
	}
}

func TestValidateTreeDirSymlinkCycleTerminates(t *testing.T) {
	root, _ := setupBoundaryRoots(t)
	dir := filepath.Join(root, "disc")
	writeTestFile(t, filepath.Join(dir, "BDMV", "STREAM", "00001.m2ts"))
	// 指向祖先目录的循环链接：校验必须终止且不误拒。
	symlinkOrSkip(t, dir, filepath.Join(dir, "BDMV", "LOOP"))

	if _, err := validateTreeWithinBoundary(dir, filepath.Join(dir, "BDMV")); err != nil {
		t.Fatalf("cycle symlink rejected: %v", err)
	}
}

func TestValidateTreeBrokenSymlinkRejected(t *testing.T) {
	root, outside := setupBoundaryRoots(t)
	dir := filepath.Join(root, "disc")
	writeTestFile(t, filepath.Join(dir, "BDMV", "STREAM", "00001.m2ts"))
	symlinkOrSkip(t, filepath.Join(outside, "gone.m2ts"), filepath.Join(dir, "BDMV", "STREAM", "broken.m2ts"))

	if _, err := validateTreeWithinBoundary(dir, filepath.Join(dir, "BDMV")); err == nil {
		t.Fatal("broken symlink silently allowed, want rejection")
	}
}
