// Package timestamps 场景检测选帧：降分辨率扫描场景切换点，按段均匀挑选，
// 跳过黑场区间；扫描失败时由调用方回退到随机时间点。
// 环境变量 MINFO_SCENE_SELECT=0 可关闭（回退旧随机行为）。

package timestamps

import (
	"context"
	"math"
	"math/rand"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"minfo/internal/system"
)

// SceneSelectEnabled 判断场景选帧是否启用（默认启用，MINFO_SCENE_SELECT=0 关闭）。
func SceneSelectEnabled() bool {
	return strings.TrimSpace(os.Getenv("MINFO_SCENE_SELECT")) != "0"
}

type blackInterval struct{ start, end float64 }

// 分段窗口扫描：每段只扫中心附近一小段（全片扫描对 4K60 太慢），
// 窗口内找场景切换点；4 路并行。
func scanWindow(ctx context.Context, ffmpeg, sourcePath string, windowStart, windowLen float64) ([]float64, []blackInterval, error) {
	scanCtx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	_, stderr, err := system.RunCommand(scanCtx, ffmpeg,
		"-hide_banner", "-nostdin",
		"-skip_frame", "nokey",
		"-ss", strconv.FormatFloat(windowStart, 'f', 2, 64),
		"-t", strconv.FormatFloat(windowLen, 'f', 2, 64),
		"-i", sourcePath,
		"-an", "-sn",
		"-vf", "scale=320:-2,blackdetect=d=0.5:pix_th=0.10,select='gt(scene,0.35)',showinfo",
		"-f", "null", "-",
	)
	if err != nil {
		return nil, nil, err
	}
	scenes := parseSceneTimes(stderr)
	for i := range scenes {
		scenes[i] += windowStart
	}
	blacks := parseBlackIntervals(stderr)
	for i := range blacks {
		blacks[i].start += windowStart
		blacks[i].end += windowStart
	}
	return scenes, blacks, nil
}

var (
	showinfoPTSPattern = regexp.MustCompile(`pts_time:([0-9]+(?:\.[0-9]+)?)`)
	blackStartPattern  = regexp.MustCompile(`black_start:([0-9]+(?:\.[0-9]+)?)`)
	blackEndPattern    = regexp.MustCompile(`black_end:([0-9]+(?:\.[0-9]+)?)`)
)

// SceneTimestampsForSource 扫描场景切换点并生成截图时间点；
// 扫描失败或无候选时返回 error，调用方回退随机。
func SceneTimestampsForSource(ctx context.Context, sourcePath string, count int) ([]string, error) {
	ffprobe, err := system.ResolveBin(system.FFprobeBinaryPath)
	if err != nil {
		return nil, err
	}
	duration, err := ProbeMediaDuration(ctx, ffprobe, sourcePath)
	if err != nil || duration <= 0 {
		return nil, err
	}
	ffmpeg, err := system.ResolveBin(system.FFmpegBinaryPath)
	if err != nil {
		return nil, err
	}

	// 每段扫中心附近窗口（30~90 秒），4 路并行；任一窗口失败只丢该段候选。
	centers, step := segmentCenters(duration, count)
	// 选帧区只有段中心 ±12% 段长，窗口扫 ±17.5% 段长已覆盖选帧区并留黑场余量。
	windowLen := step * 0.35
	if windowLen < 30 {
		windowLen = 30
	}
	if windowLen > 75 {
		windowLen = 75
	}
	if windowLen > duration {
		windowLen = duration
	}
	type result struct {
		scenes []float64
		blacks []blackInterval
	}
	results := make([]result, count)
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		center := centers[i]
		windowStart := center - windowLen/2
		if windowStart < 0 {
			windowStart = 0
		}
		wg.Add(1)
		go func(idx int, ws float64) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			sc, bl, err := scanWindow(ctx, ffmpeg, sourcePath, ws, windowLen)
			if err == nil {
				results[idx] = result{sc, bl}
			}
		}(i, windowStart)
	}
	wg.Wait()
	var scenes []float64
	var blacks []blackInterval
	for _, r := range results {
		scenes = append(scenes, r.scenes...)
		blacks = append(blacks, r.blacks...)
	}
	if len(scenes) == 0 && len(blacks) == 0 {
		return nil, errNoSceneCandidates
	}
	seconds := PickSceneSeconds(duration, count, scenes, blacks)
	if len(seconds) == 0 {
		return nil, errNoSceneCandidates
	}
	timestamps := make([]string, 0, len(seconds))
	for _, second := range seconds {
		timestamps = append(timestamps, FormatTimestamp(second))
	}
	return timestamps, nil
}

var errNoSceneCandidates = &sceneError{"no scene candidates"}

type sceneError struct{ msg string }

func (e *sceneError) Error() string { return e.msg }

func parseSceneTimes(stderr string) []float64 {
	var times []float64
	for _, line := range strings.Split(stderr, "\n") {
		if !strings.Contains(line, "showinfo") {
			continue
		}
		if m := showinfoPTSPattern.FindStringSubmatch(line); m != nil {
			if v, err := strconv.ParseFloat(m[1], 64); err == nil {
				times = append(times, v)
			}
		}
	}
	sort.Float64s(times)
	return times
}

func parseBlackIntervals(stderr string) []blackInterval {
	var intervals []blackInterval
	for _, line := range strings.Split(stderr, "\n") {
		sm := blackStartPattern.FindStringSubmatch(line)
		em := blackEndPattern.FindStringSubmatch(line)
		if sm == nil || em == nil {
			continue
		}
		start, err1 := strconv.ParseFloat(sm[1], 64)
		end, err2 := strconv.ParseFloat(em[1], 64)
		if err1 == nil && err2 == nil && end > start {
			intervals = append(intervals, blackInterval{start, end})
		}
	}
	return intervals
}

func inBlack(t float64, blacks []blackInterval) bool {
	for _, b := range blacks {
		if t >= b.start-0.5 && t <= b.end+0.5 {
			return true
		}
	}
	return false
}

// PickSceneSeconds 把时长按 count 分段，每段只在中心附近区域内选帧
// （不跨段、不贴段边界）。每段目标点在中心附近随机偏移（±12% 本地段长，
// 仍在扫描窗口覆盖的选帧区内），优先选离目标点最近的场景切换点
// （切换后 +1 秒避开转场帧），这样同一视频每次生成合图/截图选帧不同；
// 并强制相邻两格保持足够间隔，避免拼图相邻格落到同一场景；
// 无候选或候选落在黑场时用随机目标点并避开黑场。段中心带
// 后段权重（见 segmentCenters）：前段少截、后段多覆盖。
func PickSceneSeconds(duration float64, count int, scenes []float64, blacks []blackInterval) []int {
	return pickSceneSeconds(duration, count, scenes, blacks, rand.New(rand.NewSource(time.Now().UnixNano())))
}

func pickSceneSeconds(duration float64, count int, scenes []float64, blacks []blackInterval, rng *rand.Rand) []int {
	if duration <= 0 || count <= 0 {
		return nil
	}
	centers, step := segmentCenters(duration, count)
	minGap := step * 0.55
	used := make(map[int]struct{}, count)
	values := make([]int, 0, count)
	prev := -1e18
	for i := 0; i < count; i++ {
		center := centers[i]
		// 本地段长：与相邻段中心的距离（后段权重下后段略密）。
		local := step
		if count > 1 {
			if i == 0 {
				local = centers[1] - centers[0]
			} else if i == count-1 {
				local = centers[i] - centers[i-1]
			} else {
				local = (centers[i+1] - centers[i-1]) / 2
			}
		}
		// 只在段中心附近 ±12% 本地段长选帧，相邻格不会贴得太近。
		zoneStart, zoneEnd := center-local*0.12, center+local*0.12
		// 随机偏移目标点：每次落在选帧区内不同位置，选出的场景点随之变化。
		target := center
		if rng != nil {
			target = center + (rng.Float64()*2-1)*local*0.12
		}
		best := -1.0
		bestDist := 1e18
		for _, s := range scenes {
			candidate := s + 1.0 // 切换后 1 秒，避开转场/淡入帧
			if candidate < zoneStart || candidate >= zoneEnd {
				continue
			}
			if candidate-prev < minGap {
				continue
			}
			if inBlack(candidate, blacks) || inBlack(float64(int(candidate)), blacks) {
				continue
			}
			if dist := absFloat(candidate - target); dist < bestDist {
				bestDist, best = dist, candidate
			}
		}
		pick := target
		if best >= 0 {
			pick = best
		} else if inBlack(pick, blacks) {
			// 目标点落在黑场：向选帧区两侧找最近的非黑位置
			for offset := 1.0; offset < local*0.24; offset += 1.0 {
				if target+offset < zoneEnd && !inBlack(target+offset, blacks) && !inBlack(float64(int(target+offset)), blacks) {
					pick = target + offset
					break
				}
				if target-offset >= zoneStart && target-offset-prev >= minGap && !inBlack(target-offset, blacks) && !inBlack(float64(int(target-offset)), blacks) {
					pick = target - offset
					break
				}
			}
		}
		value := int(pick)
		if value < 0 {
			value = 0
		}
		if maxSecond := int(duration); maxSecond > 0 && value >= maxSecond {
			value = maxSecond - 1
		}
		for try := 0; try < 8; try++ {
			if _, exists := used[value]; !exists {
				break
			}
			value++
		}
		used[value] = struct{}{}
		prev = float64(value)
		values = append(values, value)
	}
	sort.Ints(values)
	return values
}

func absFloat(v float64) float64 {
	if v < 0 {
		return -v
	}
	return v
}

// segmentCenters 返回 count 个选帧段中心和平均段长。中心位置经
// x^0.75 后移：前段（访谈/剧情铺垫）密度低、后段密度高，
// 但仍覆盖全片主体、相邻间隔不小于约 0.7 个平均段长。
// 以 2 小时 20 格拼图为例：第一格中心约 16:40，前半段 7 格、
// 后半段 13 格。
func segmentCenters(duration float64, count int) ([]float64, float64) {
	start, end := segmentRange(duration)
	step := (end - start) / float64(count)
	centers := make([]float64, count)
	for i := 0; i < count; i++ {
		x := (float64(i) + 0.5) / float64(count)
		centers[i] = start + (end-start)*math.Pow(x, 0.75)
	}
	return centers, step
}

// segmentRange 给出选帧范围：片头跳过更多（访谈/铺垫段，
// 长片最多跳 10 分钟），片尾只避开演职员表（最多 4 分钟）。
func segmentRange(duration float64) (float64, float64) {
	start, end := 0.0, duration
	if duration > 120 {
		start = duration * 0.10
		if start < 15 {
			start = 15
		}
		if start > 600 {
			start = 600
		}
		tail := duration * 0.04
		if tail < 10 {
			tail = 10
		}
		if tail > 240 {
			tail = 240
		}
		end = duration - tail
		if end <= start {
			start, end = 0, duration
		}
	}
	return start, end
}
