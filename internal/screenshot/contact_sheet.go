// Package screenshot 本地新增：缩略图合图（contact sheet，格数可自定义，默认 20）。
// 截图流程完成后，用项目自带截图引擎（HDR 色调映射/字幕/SAR 与正常截图一致）
// 额外截取多帧拼成一张格子图，与正常截图一起进入 ZIP / 图床链接输出。

package screenshot

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"minfo/internal/media"
	screenshottimestamps "minfo/internal/screenshot/timestamps"
	"minfo/internal/taskprogress"
)

const (
	contactSheetCount    = DefaultContactSheetCount
	contactSheetCols     = 4
	contactSheetThumbW   = 2560
	contactSheetFileName = "contact-sheet.jpg"
)

// appendContactSheet 在截图结果后追加合图文件；失败只记日志，不影响主流程。
func appendContactSheet(ctx context.Context, inputPath, outputDir, subtitleMode, hdrProcessor, sizeMode string, contactCount int, result *ScreenshotsResult, onLog LogHandler) {
	contactCount = normalizeContactSheetCount(contactCount)
	if onLog != nil {
		onLog(fmt.Sprintf("[合图] 开始生成 %d 格缩略图合图（额外截取 %d 帧）...", contactCount, contactCount))
	}
	sheet, frameCount, err := GenerateContactSheet(ctx, inputPath, outputDir, ContactSheetOptions{Count: contactCount, SubtitleMode: subtitleMode, HDRProcessor: hdrProcessor, SizeMode: sizeMode}, onLog)
	if err != nil {
		msg := "[合图] 生成失败，已跳过: " + err.Error()
		if onLog != nil {
			onLog(msg)
		}
		result.Logs = mergeUploadLogs(result.Logs, msg)
		return
	}
	result.Files = append(result.Files, sheet)
	msg := fmt.Sprintf("[合图] 已生成 %d 格缩略图合图 contact-sheet.jpg", frameCount)
	if onLog != nil {
		onLog(msg)
	}
	result.Logs = mergeUploadLogs(result.Logs, msg)
}

// ContactSheetOptions 描述合图生成参数；零值使用默认 20 格 / 4 列 / 2560 宽，
// 字幕、HDR 与 SAR 选项与普通截图共用同一套规范化默认值（auto / libplacebo / auto）。
type ContactSheetOptions struct {
	Count        int
	Cols         int
	ThumbWidth   int
	SubtitleMode string
	HDRProcessor string
	SizeMode     string
}

func (o ContactSheetOptions) normalized() ContactSheetOptions {
	o.Count = normalizeContactSheetCount(o.Count)
	if o.Cols <= 0 {
		o.Cols = contactSheetCols
	}
	if o.Cols > 10 {
		o.Cols = 10
	}
	if o.ThumbWidth <= 0 {
		o.ThumbWidth = contactSheetThumbW
	}
	if o.ThumbWidth < 160 {
		o.ThumbWidth = 160
	}
	if o.ThumbWidth > 3840 {
		o.ThumbWidth = 3840
	}
	o.SubtitleMode = NormalizeSubtitleMode(o.SubtitleMode)
	o.HDRProcessor = NormalizeHDRProcessor(o.HDRProcessor)
	o.SizeMode = NormalizeSizeMode(o.SizeMode)
	return o
}

// GenerateContactSheet 用截图引擎生成合图，返回合图路径与实际截取帧数（可能少于请求格数）。
// 独立合图接口与截图附带合图共用此入口，确保 HDR 色调映射、字幕与 SAR 行为一致。
func GenerateContactSheet(ctx context.Context, inputPath, outputDir string, options ContactSheetOptions, onLog LogHandler) (string, int, error) {
	options = options.normalized()
	sourcePath, cleanupSource, err := media.ResolveScreenshotSource(ctx, inputPath)
	if err != nil {
		return "", 0, err
	}
	defer cleanupSource()
	duration, err := probeMediaDuration(ctx, sourcePath)
	if err != nil || duration <= 0 {
		return "", 0, fmt.Errorf("无法读取视频时长")
	}

	framesDir, err := os.MkdirTemp(outputDir, "contact-frames-*")
	if err != nil {
		return "", 0, err
	}
	defer os.RemoveAll(framesDir)

	start := duration * 0.05
	end := duration * 0.95
	timestamps := make([]string, 0, options.Count)
	for i := 0; i < options.Count; i++ {
		pos := duration / 2
		if options.Count > 1 {
			pos = start + (end-start)*float64(i)/float64(options.Count-1)
		}
		timestamps = append(timestamps, screenshottimestamps.SecToHMS(pos))
	}
	// 场景检测选帧（与普通截图一致，MINFO_SCENE_SELECT=0 关闭）：合图每格
	// 优先取场景切换后的代表帧并跳过黑场；失败保留均匀时间点。
	if screenshottimestamps.SceneSelectEnabled() {
		if sceneTimestamps, err := screenshottimestamps.SceneTimestampsForSource(ctx, sourcePath, options.Count); err == nil && len(sceneTimestamps) > 0 {
			timestamps = sceneTimestamps
			if onLog != nil {
				onLog("[合图] 已按场景检测选帧（跳过黑场/转场）。")
			}
		} else if onLog != nil {
			onLog("[合图] 场景检测选帧不可用，使用均匀时间点。")
		}
	}

	// 用自带截图引擎截帧：HDR/DV 色调映射、字幕、SAR 处理与正常截图一致。
	// 合图固定 JPG，避免 PNG 体积过大。
	// 合图进度以统一 [进度] 合图 x/格数 格式输出，供任务进度条计入合图阶段；
	// 引擎自身日志仍加 [合图] 前缀，避免与主截图进度混淆。
	if onLog != nil {
		onLog(taskprogress.FormatStep(taskprogress.StageContact, 0, options.Count, fmt.Sprintf("正在截取第 1/%d 张合图帧。", options.Count)))
	}
	// 中间帧用 JPG（q=1）：4K PNG 编码/解码是合图主要开销之一，最终拼图本就是 JPG。
	// 2 路并行截帧（独立引擎/子目录）：串行逐张 seek+解码+色调映射是最大瓶颈。
	frames, err := captureContactFrames(ctx, sourcePath, framesDir, options, timestamps, onLog)
	if err != nil {
		return "", 0, fmt.Errorf("引擎截帧失败: %w", err)
	}
	if len(frames) == 0 {
		return "", 0, fmt.Errorf("引擎未生成任何帧")
	}
	if len(frames) < options.Count && onLog != nil {
		onLog(fmt.Sprintf("[合图] 实际截取 %d 帧（少于 %d 帧），按 %d 格拼接", len(frames), options.Count, len(frames)))
	}

	if onLog != nil {
		onLog(taskprogress.FormatStep(taskprogress.StageContact, options.Count, options.Count, "正在缩放合图帧，准备拼接。"))
	}
	// 统一缩放并重命名为序号，供 tile 滤镜按序拼接。
	seqDir, err := os.MkdirTemp(outputDir, "contact-seq-*")
	if err != nil {
		return "", 0, err
	}
	defer os.RemoveAll(seqDir)
	if err := scaleContactFrames(ctx, frames, seqDir, options.ThumbWidth); err != nil {
		return "", 0, err
	}

	if onLog != nil {
		onLog(fmt.Sprintf("[合图] %d 帧截取完成，正在拼接合图...", len(frames)))
		onLog(taskprogress.FormatStep(taskprogress.StageContact, options.Count, options.Count, "正在拼接合图。"))
	}
	rows := (len(frames) + options.Cols - 1) / options.Cols
	sheetPath := filepath.Join(outputDir, contactSheetFileName)
	tileArgs := []string{
		"-hide_banner", "-loglevel", "error", "-y",
		"-framerate", "1",
		"-i", filepath.Join(seqDir, "%02d.jpg"),
		"-vf", contactTileFilter(options.Cols, rows),
		"-frames:v", "1",
		"-pix_fmt", "yuvj444p",
		"-q:v", "1",
		sheetPath,
	}
	if outBytes, err := exec.CommandContext(ctx, "ffmpeg", tileArgs...).CombinedOutput(); err != nil {
		return "", 0, fmt.Errorf("拼接失败: %s", strings.TrimSpace(string(outBytes)))
	}
	// 图床单图上限约 10MB：超 9MB 时逐档降质量重编码（最多 3 档）直到 ≤9MB，
	// 每档都从原始合图编码、保留 yuvj444p，避免反复劣化。
	if err := shrinkContactSheet(ctx, sheetPath, onLog); err != nil && onLog != nil {
		onLog("[合图] 合图压缩失败，保留原图: " + err.Error())
	}
	return sheetPath, len(frames), nil
}

// captureContactFrames 把时间点轮流分给 2 个独立引擎并行截帧
// （MINFO_CONTACT_WORKERS 可调 1-4，默认 2；少于 8 张时单路）。
// 每路独立子目录与运行器状态，日志加锁串行输出，进度按全局完成数计。
func captureContactFrames(ctx context.Context, sourcePath, framesDir string, options ContactSheetOptions, timestamps []string, onLog LogHandler) ([]string, error) {
	workers := 2
	if v, err := strconv.Atoi(strings.TrimSpace(os.Getenv("MINFO_CONTACT_WORKERS"))); err == nil {
		workers = v
	}
	if workers < 1 {
		workers = 1
	}
	if workers > 4 {
		workers = 4
	}
	if len(timestamps) < 8 {
		workers = 1
	}
	if workers > len(timestamps) {
		workers = len(timestamps)
	}
	if workers <= 0 {
		return nil, fmt.Errorf("无合图时间点")
	}
	chunks := make([][]string, workers)
	for i, ts := range timestamps {
		chunks[i%workers] = append(chunks[i%workers], ts)
	}
	var logMu sync.Mutex
	var completed atomic.Int64
	safeLog := func(line string) {
		if onLog == nil {
			return
		}
		logMu.Lock()
		defer logMu.Unlock()
		onLog(line)
	}
	results := make([][]string, workers)
	errs := make([]error, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			dir := filepath.Join(framesDir, fmt.Sprintf("worker-%d", w))
			engineLog := func(line string) {
				safeLog("[合图] " + line)
				event, ok := taskprogress.ParseLogLine(line)
				if !ok || event.Kind != taskprogress.KindStep {
					return
				}
				switch event.Stage {
				case taskprogress.StageCaptureStart:
					done := int(completed.Load())
					safeLog(taskprogress.FormatStep(taskprogress.StageContact, done, options.Count,
						fmt.Sprintf("已截取 %d/%d 张，正在截取合图帧。", done, options.Count)))
				case taskprogress.StageCaptureDone:
					done := int(completed.Add(1))
					if done < options.Count {
						safeLog(taskprogress.FormatStep(taskprogress.StageContact, done, options.Count,
							fmt.Sprintf("已截取 %d/%d 张，正在截取合图帧。", done, options.Count)))
					} else {
						safeLog(taskprogress.FormatStep(taskprogress.StageContact, done, options.Count, "合图帧已截完，正在拼接合图。"))
					}
				}
			}
			res, err := runEngineScreenshotsAtTimestamps(ctx, sourcePath, dir, VariantJPG,
				options.SubtitleMode, options.HDRProcessor, options.SizeMode, chunks[w], false, true, engineLog)
			results[w] = res.Files
			errs[w] = err
		}(w)
	}
	wg.Wait()
	var frames []string
	for w := range results {
		frames = append(frames, results[w]...)
		if errs[w] != nil && len(results[w]) == 0 {
			// 单路全失败才报错；部分帧成功时按实际帧数拼接（与旧行为一致）。
			if len(frames) == 0 {
				return nil, errs[w]
			}
		}
	}
	// 按文件名（时间戳）排序，并行子目录不影响拼图顺序。
	sort.Slice(frames, func(i, j int) bool { return filepath.Base(frames[i]) < filepath.Base(frames[j]) })
	return frames, nil
}

// contactTileFilter 拼接滤镜：格子间留白色空隙（padding/margin），画面不贴在一起，看着整齐。
func contactTileFilter(cols, rows int) string {
	return fmt.Sprintf("tile=%dx%d:padding=20:margin=20:color=white,format=yuvj444p", cols, rows)
}

// contactFrameTimestampLabel 从帧文件名（01h02m03s.jpg）解析实际截取时间点，
// 格式化为右下角时间戳标签；解析不了返回空串（不画标签）。
func contactFrameTimestampLabel(framePath string) string {
	base := filepath.Base(framePath)
	base = strings.TrimSuffix(base, filepath.Ext(base))
	var h, m, sec int
	if _, err := fmt.Sscanf(base, "%dh%dm%ds", &h, &m, &sec); err != nil || m > 59 || sec > 59 {
		return ""
	}
	return fmt.Sprintf("%02d:%02d:%02d", h, m, sec)
}

// contactScaleFilter 缩放滤镜；label 非空时在右下角叠加半透明黑底白字时间戳，
// 字号随格宽缩放（2560 宽约 64px），整图缩小时仍可读。
func contactScaleFilter(thumbWidth int, label string) string {
	scale := fmt.Sprintf("scale=min(%d\\,iw):-2:flags=lanczos", thumbWidth)
	if label == "" {
		return scale
	}
	fontSize := thumbWidth / 40
	if fontSize < 16 {
		fontSize = 16
	}
	pad := fontSize / 2
	escaped := strings.ReplaceAll(label, ":", "\\:")
	return fmt.Sprintf("%s,drawtext=font='Sans':text='%s':fontsize=%d:fontcolor=white:box=1:boxcolor=black@0.55:boxborderw=%d:x=w-tw-%d:y=h-th-%d",
		scale, escaped, fontSize, fontSize/4, pad, pad)
}

// scaleContactFrames 并行（4 路）把中间帧缩放为序号 JPG，供 tile 按序拼接。
// 序号输出与帧顺序一一对应，并行不影响拼图顺序；任一帧失败返回该帧错误。
func scaleContactFrames(ctx context.Context, frames []string, seqDir string, thumbWidth int) error {
	workers := 4
	if len(frames) < workers {
		workers = len(frames)
	}
	if workers <= 0 {
		return nil
	}
	type job struct {
		index int
		frame string
	}
	jobs := make(chan job)
	errs := make([]error, len(frames))
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				out := filepath.Join(seqDir, fmt.Sprintf("%02d.jpg", j.index+1))
				label := contactFrameTimestampLabel(j.frame)
				args := []string{
					"-hide_banner", "-loglevel", "error", "-y",
					"-i", j.frame,
					"-vf", contactScaleFilter(thumbWidth, label),
					"-q:v", "2",
					out,
				}
				if outBytes, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
					// 时间戳绘制失败（如环境缺字体）时退回无时间戳缩放，不让整张合图失败。
					if label == "" {
						errs[j.index] = fmt.Errorf("第 %d 帧缩放失败: %s", j.index+1, strings.TrimSpace(string(outBytes)))
						continue
					}
					args[7] = contactScaleFilter(thumbWidth, "")
					if outBytes, err := exec.CommandContext(ctx, "ffmpeg", args...).CombinedOutput(); err != nil {
						errs[j.index] = fmt.Errorf("第 %d 帧缩放失败: %s", j.index+1, strings.TrimSpace(string(outBytes)))
					}
				}
			}
		}()
	}
	for i, frame := range frames {
		jobs <- job{i, frame}
	}
	close(jobs)
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

const contactSheetMaxBytes = 9 * 1024 * 1024

// shrinkContactSheet 把超过 9MB 的合图逐档降质量重编码到 ≤9MB（最多 3 档）。
func shrinkContactSheet(ctx context.Context, sheetPath string, onLog LogHandler) error {
	info, err := os.Stat(sheetPath)
	if err != nil || info.Size() <= contactSheetMaxBytes {
		return nil
	}
	origPath := sheetPath + ".orig.jpg"
	if err := os.Rename(sheetPath, origPath); err != nil {
		return err
	}
	defer os.Remove(origPath)
	for _, quality := range []string{"4", "7", "10"} {
		tmpSheet := sheetPath + ".tmp.jpg"
		reArgs := []string{"-hide_banner", "-loglevel", "error", "-y", "-i", origPath,
			"-pix_fmt", "yuvj444p", "-q:v", quality, tmpSheet}
		if outBytes, err := exec.CommandContext(ctx, "ffmpeg", reArgs...).CombinedOutput(); err != nil {
			_ = os.Remove(tmpSheet)
			_ = os.Rename(origPath, sheetPath)
			return fmt.Errorf("q=%s 重编码失败: %s", quality, strings.TrimSpace(string(outBytes)))
		}
		if err := os.Rename(tmpSheet, sheetPath); err != nil {
			_ = os.Remove(tmpSheet)
			_ = os.Rename(origPath, sheetPath)
			return err
		}
		if info, err := os.Stat(sheetPath); err == nil {
			if onLog != nil {
				onLog(fmt.Sprintf("[合图] 合图超 9MB，q=%s 重编码后 %.1fMB", quality, float64(info.Size())/1024/1024))
			}
			if info.Size() <= contactSheetMaxBytes {
				return nil
			}
		}
	}
	return nil
}

func probeMediaDuration(ctx context.Context, path string) (float64, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "ffprobe",
		"-v", "error",
		"-show_entries", "format=duration",
		"-of", "default=nk=1:nw=1",
		path,
	).Output()
	if err != nil {
		return 0, err
	}
	return strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
}
