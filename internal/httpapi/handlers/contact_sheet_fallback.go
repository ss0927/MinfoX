package handlers

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"minfo/internal/screenshot"
)

// generateContactSheet 可在测试中替换，避免降级逻辑测试依赖真实媒体与 ffmpeg。
var generateContactSheet = screenshot.GenerateContactSheet

var contactSheetAbsolutePathPattern = regexp.MustCompile(`/(?:[^\s:'"<>]+/)+[^\s:'"<>]*`)

// generateContactSheetWithFallback 先按用户选择生成；失败后依次关闭字幕、
// 再同时关闭 HDR 重试。上下文取消/超时时不做无意义重试。
func generateContactSheetWithFallback(ctx context.Context, inputPath, tmpDir string, options screenshot.ContactSheetOptions) (string, error) {
	return generateContactSheetWithFallbackAndLog(ctx, inputPath, tmpDir, options, nil)
}

// generateContactSheetWithFallbackAndLog 同上，另把引擎日志转发给 onLog（独立合图进度条/日志用）。
func generateContactSheetWithFallbackAndLog(ctx context.Context, inputPath, tmpDir string, options screenshot.ContactSheetOptions, onLog screenshot.LogHandler) (string, error) {
	attempts := contactSheetFallbackAttempts(options)
	var lastErr error
	for i, attempt := range attempts {
		attemptDir := filepath.Join(tmpDir, fmt.Sprintf("attempt-%d", i+1))
		if err := os.MkdirAll(attemptDir, 0o700); err != nil {
			return "", err
		}

		var engineLines []string
		collectLog := func(line string) {
			line = strings.TrimSpace(line)
			if line == "" {
				return
			}
			if onLog != nil {
				onLog(line)
			}
			engineLines = append(engineLines, line)
			if len(engineLines) > 20 {
				engineLines = engineLines[len(engineLines)-20:]
			}
		}

		sheetPath, _, err := generateContactSheet(ctx, inputPath, attemptDir, attempt, collectLog)
		if err == nil {
			if i > 0 {
				log.Printf("[contact-sheet] generation succeeded after fallback attempt=%d subtitle_mode=%s hdr_processor=%s", i+1, attempt.SubtitleMode, attempt.HDRProcessor)
			}
			return sheetPath, nil
		}

		lastErr = err
		if onLog != nil && i+1 < len(attempts) && ctx.Err() == nil {
			onLog("[合图] 本次生成失败，正在降级重试（关闭字幕/HDR）。")
		}
		log.Printf("[contact-sheet] generation failed attempt=%d/%d subtitle_mode=%s hdr_processor=%s error=%s engine_tail=%q",
			i+1, len(attempts), attempt.SubtitleMode, attempt.HDRProcessor,
			sanitizeContactSheetError(err.Error(), inputPath, tmpDir),
			sanitizeContactSheetError(strings.Join(engineLines, " | "), inputPath, tmpDir))
		if ctx.Err() != nil {
			break
		}
	}
	if len(attempts) > 1 && ctx.Err() == nil {
		return "", fmt.Errorf("%w（已自动降级重试：关闭字幕、关闭 HDR）", lastErr)
	}
	return "", lastErr
}

func contactSheetFallbackAttempts(options screenshot.ContactSheetOptions) []screenshot.ContactSheetOptions {
	attempts := []screenshot.ContactSheetOptions{options}

	noSubtitle := options
	noSubtitle.SubtitleMode = screenshot.SubtitleModeOff
	if noSubtitle != options {
		attempts = append(attempts, noSubtitle)
	}

	noSubtitleNoHDR := noSubtitle
	noSubtitleNoHDR.HDRProcessor = screenshot.HDRProcessorOff
	if noSubtitleNoHDR != attempts[len(attempts)-1] {
		attempts = append(attempts, noSubtitleNoHDR)
	}
	return attempts
}

// sanitizeContactSheetError 脱敏服务端日志：不记录完整媒体/临时路径，
// 只保留错误与 ffmpeg stderr 尾部关键信息，并限制长度。
func sanitizeContactSheetError(message, inputPath, tmpDir string) string {
	message = strings.TrimSpace(message)
	for _, path := range []string{inputPath, tmpDir} {
		if path != "" {
			message = strings.ReplaceAll(message, path, "[path]")
		}
	}
	message = contactSheetAbsolutePathPattern.ReplaceAllString(message, "[path]")
	message = strings.Join(strings.Fields(message), " ")
	const maxLen = 2000
	if len(message) > maxLen {
		message = "…" + message[len(message)-maxLen:]
	}
	return message
}
