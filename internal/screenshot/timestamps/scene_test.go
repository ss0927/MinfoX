package timestamps

import (
	"math/rand"
	"testing"
)

func TestPickSceneSecondsPrefersSceneNearCenter(t *testing.T) {
	// 600s, 5 段（片头跳 60s，后段权重），段中心约 152/269/367/455/537
	scenes := []float64{151, 250, 366, 450}
	got := pickSceneSeconds(600, 5, scenes, nil, nil)
	if len(got) != 5 {
		t.Fatalf("len=%d", len(got))
	}
	if got[0] != 152 { // 151+1
		t.Fatalf("got[0]=%d want 152", got[0])
	}
	if got[2] != 367 {
		t.Fatalf("got[2]=%d want 367", got[2])
	}
}

func TestPickSceneSecondsSkipsBlack(t *testing.T) {
	scenes := []float64{151}
	blacks := []blackInterval{{145, 159}}
	got := PickSceneSeconds(600, 5, scenes, blacks)
	if got[0] >= 145 && got[0] <= 159 {
		t.Fatalf("pick %d inside black interval", got[0])
	}
}

func TestPickSceneSecondsMinGap(t *testing.T) {
	// 2 小时 20 格：平均段长 318s，后段权重下相邻中心最小间隔约 240s，
	// 即使场景点都贴在段边界也不能选得太近。
	var scenes []float64
	for s := 0.0; s < 7200; s += 10 {
		scenes = append(scenes, s)
	}
	got := PickSceneSeconds(7200, 20, scenes, nil)
	if len(got) != 20 {
		t.Fatalf("len=%d", len(got))
	}
	for i := 1; i < len(got); i++ {
		if gap := got[i] - got[i-1]; gap < 200 {
			t.Fatalf("gap %d->%d = %ds too small", got[i-1], got[i], gap)
		}
	}
}

func TestParseSceneAndBlack(t *testing.T) {
	stderr := "[Parsed_showinfo_2 @ 0x1] n:0 pts:123 pts_time:12.5 duration:0.04\n" +
		"[blackdetect @ 0x2] black_start:20 black_end:23.5 black_duration:3.5\n"
	scenes := parseSceneTimes(stderr)
	if len(scenes) != 1 || scenes[0] != 12.5 {
		t.Fatalf("scenes=%v", scenes)
	}
	blacks := parseBlackIntervals(stderr)
	if len(blacks) != 1 || blacks[0].start != 20 || blacks[0].end != 23.5 {
		t.Fatalf("blacks=%v", blacks)
	}
}

func TestSegmentCentersLaterWeight(t *testing.T) {
	// 后段权重：第一格中心晚于均匀位置，最后一格仍在片尾 margin 内，
	// 前半段格数少于后半段覆盖密度（中心整体后移）。
	centers, _ := segmentCenters(7200, 20)
	// 片头跳过 600s，第一格中心约 1000s（16:40），明显晚于均匀位置。
	if centers[0] < 900 {
		t.Fatalf("first center %v not shifted later", centers[0])
	}
	if centers[19] >= 6960 {
		t.Fatalf("last center %v beyond tail margin", centers[19])
	}
	early := 0
	for _, c := range centers {
		if c < 3600 {
			early++
		}
	}
	if early > 7 {
		t.Fatalf("early half has %d/20 centers, want <=7", early)
	}
}

func TestPickSceneSecondsRandomOffsetVaries(t *testing.T) {
	// 场景点密集时，不同随机种子应选出不同时间点；同一种子可复现。
	var scenes []float64
	for sec := 0.0; sec < 7200; sec += 5 {
		scenes = append(scenes, sec)
	}
	a := pickSceneSeconds(7200, 20, scenes, nil, rand.New(rand.NewSource(1)))
	b := pickSceneSeconds(7200, 20, scenes, nil, rand.New(rand.NewSource(2)))
	a2 := pickSceneSeconds(7200, 20, scenes, nil, rand.New(rand.NewSource(1)))
	diff := 0
	for i := range a {
		if a[i] != b[i] {
			diff++
		}
		if a[i] != a2[i] {
			t.Fatalf("same seed not reproducible at %d: %d vs %d", i, a[i], a2[i])
		}
	}
	if diff < 10 {
		t.Fatalf("random offset barely varies: only %d/20 differ (%v vs %v)", diff, a, b)
	}
	// 随机偏移下相邻间隔仍足够大、不贴邻。
	for _, got := range [][]int{a, b} {
		for i := 1; i < len(got); i++ {
			if gap := got[i] - got[i-1]; gap < 200 {
				t.Fatalf("gap %d->%d = %ds too small", got[i-1], got[i], gap)
			}
		}
	}
}

func TestPickSceneSecondsRandomFallbackVaries(t *testing.T) {
	// 无场景候选时回退随机目标点，每次也应不同。
	a := pickSceneSeconds(7200, 20, nil, nil, rand.New(rand.NewSource(3)))
	b := pickSceneSeconds(7200, 20, nil, nil, rand.New(rand.NewSource(4)))
	diff := 0
	for i := range a {
		if a[i] != b[i] {
			diff++
		}
	}
	if diff < 10 {
		t.Fatalf("fallback barely varies: only %d/20 differ", diff)
	}
}
