// Package system 提供外部命令执行和实时输出转发能力。

package system

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"sync"
)

// maxStderrBytes 限制外部命令 stderr 的保留上限：只保留末尾内容，
// 避免 ffmpeg 等命令长时间刷日志时无上限占用内存或临时磁盘。
// stdout 不截断（MediaInfo/BDInfo 等调用方需要完整输出）。
const maxStderrBytes = 256 * 1024

// tailBuffer 是只保留末尾 max 字节的并发安全写入器；发生截断时在
// String 结果前加明确标记，保留最有诊断价值的错误末尾。
type tailBuffer struct {
	mu        sync.Mutex
	buf       []byte
	max       int
	truncated bool
}

func newTailBuffer(max int) *tailBuffer {
	return &tailBuffer{max: max}
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(p) >= t.max {
		t.buf = append(t.buf[:0], p[len(p)-t.max:]...)
		t.truncated = true
		return len(p), nil
	}
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append(t.buf[:0], t.buf[len(t.buf)-t.max:]...)
		t.truncated = true
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.truncated {
		return "[stderr 已截断，仅保留末尾]\n" + string(t.buf)
	}
	return string(t.buf)
}

const (
	FFmpegBinaryPath    = "/usr/bin/ffmpeg"
	FFprobeBinaryPath   = "/usr/bin/ffprobe"
	MediaInfoBinaryPath = "/usr/bin/mediainfo"
	OxiPNGBinaryPath    = "/usr/bin/oxipng"
	PNGQuantBinaryPath  = "/usr/bin/pngquant"
	MkbrrBinaryPath     = "/usr/local/bin/mkbrr"
	BDInfoBinaryPath    = "/usr/local/bin/bdinfo"
	BDSubBinaryPath     = "/usr/local/bin/bdsub"
	MountBinaryPath     = "/bin/mount"
	UmountBinaryPath    = "/bin/umount"
	ModprobeBinaryPath  = "/sbin/modprobe"
)

// ResolveBin 会校验固定路径的可执行文件当前可用，并返回该固定路径。
func ResolveBin(path string) (string, error) {
	if _, err := exec.LookPath(path); err != nil {
		return "", fmt.Errorf("%s not found", path)
	}
	return path, nil
}

// RunCommand 会在默认工作目录中执行外部命令，并返回完整 stdout、stderr 和错误状态。
func RunCommand(ctx context.Context, bin string, args ...string) (string, string, error) {
	return runCommand(ctx, "", bin, args...)
}

// RunCommandInDir 会在指定目录中执行外部命令，并返回完整 stdout、stderr 和错误状态。
func RunCommandInDir(ctx context.Context, dir, bin string, args ...string) (string, string, error) {
	return runCommand(ctx, dir, bin, args...)
}

// OutputLineHandler 处理实时命令输出的单行内容。
type OutputLineHandler func(stream, line string)

// RunCommandLive 会执行外部命令，并把输出按行实时转发给调用方。
func RunCommandLive(ctx context.Context, bin string, onLine OutputLineHandler, args ...string) (string, string, error) {
	return runCommandLive(ctx, "", bin, onLine, args...)
}

// RunCommandInDirLive 会在指定目录中执行外部命令，并把输出按行实时转发给调用方。
func RunCommandInDirLive(ctx context.Context, dir, bin string, onLine OutputLineHandler, args ...string) (string, string, error) {
	return runCommandLive(ctx, dir, bin, onLine, args...)
}

// runCommand 在指定目录启动命令，并完整收集 stdout 和 stderr。
func runCommand(ctx context.Context, dir, bin string, args ...string) (string, string, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = commandEnv(ctx, bin)
	setCommandProcessGroup(cmd)

	stdoutFile, err := os.CreateTemp("", "minfo-stdout-*")
	if err != nil {
		return "", "", err
	}
	defer os.Remove(stdoutFile.Name())
	defer stdoutFile.Close()

	stderrBuf := newTailBuffer(maxStderrBytes)

	cmd.Stdout = stdoutFile
	cmd.Stderr = stderrBuf

	if err := cmd.Start(); err != nil {
		return "", "", err
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var waitErr error
	select {
	case waitErr = <-waitCh:
	case <-ctx.Done():
		killCommandProcessGroup(cmd)
		waitErr = ctx.Err()
		<-waitCh
	}

	stdoutData, _ := os.ReadFile(stdoutFile.Name())
	return string(stdoutData), stderrBuf.String(), waitErr
}

// runCommandLive 在命令运行过程中按行转发输出，同时保留完整 stdout 和 stderr。
func runCommandLive(ctx context.Context, dir, bin string, onLine OutputLineHandler, args ...string) (string, string, error) {
	cmd := exec.Command(bin, args...)
	cmd.Dir = dir
	cmd.Env = commandEnv(ctx, bin)
	setCommandProcessGroup(cmd)

	var stdoutBuf bytes.Buffer
	stderrBuf := newTailBuffer(maxStderrBytes)
	stdoutWriter := io.Writer(&stdoutBuf)
	stderrWriter := io.Writer(stderrBuf)

	var stdoutRelay *lineRelayWriter
	var stderrRelay *lineRelayWriter
	if onLine != nil {
		stdoutRelay = newLineRelayWriter("stdout", onLine)
		stderrRelay = newLineRelayWriter("stderr", onLine)
		stdoutWriter = io.MultiWriter(&stdoutBuf, stdoutRelay)
		stderrWriter = io.MultiWriter(stderrBuf, stderrRelay)
	}

	cmd.Stdout = stdoutWriter
	cmd.Stderr = stderrWriter

	if err := cmd.Start(); err != nil {
		return "", "", err
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	var waitErr error
	select {
	case waitErr = <-waitCh:
	case <-ctx.Done():
		killCommandProcessGroup(cmd)
		waitErr = ctx.Err()
		<-waitCh
	}

	if stdoutRelay != nil {
		stdoutRelay.Flush()
	}
	if stderrRelay != nil {
		stderrRelay.Flush()
	}

	return stdoutBuf.String(), stderrBuf.String(), waitErr
}
