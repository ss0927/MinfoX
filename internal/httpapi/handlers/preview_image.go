package handlers

// 页面内预览图：合图原图约 10240px 宽、单张 4K 截图也很大，手机浏览器
// 在页面里直接解码原图很慢甚至显示不出来（点开查看器却能看）。
// 预览接口改为下发缩小版（最宽 1600px JPG，生成一次缓存到同目录），
// 下载/查看原图仍走原文件，画质不受影响。缩小失败时回退原图。

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const previewImageMaxWidth = 1600

var previewImageLocks sync.Map // path -> *sync.Mutex

func previewImagePath(srcPath string) string {
	ext := filepath.Ext(srcPath)
	return strings.TrimSuffix(srcPath, ext) + ".preview.jpg"
}

// ensurePreviewImage 返回缩小版预览图路径；失败返回空串，调用方回退原图。
func ensurePreviewImage(srcPath string) string {
	dstPath := previewImagePath(srcPath)
	if info, err := os.Stat(dstPath); err == nil && info.Size() > 0 {
		return dstPath
	}
	lockAny, _ := previewImageLocks.LoadOrStore(dstPath, &sync.Mutex{})
	lock := lockAny.(*sync.Mutex)
	lock.Lock()
	defer lock.Unlock()
	if info, err := os.Stat(dstPath); err == nil && info.Size() > 0 {
		return dstPath
	}
	tmpPath := dstPath + ".tmp.jpg"
	defer os.Remove(tmpPath)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "ffmpeg",
		"-v", "error", "-y",
		"-i", srcPath,
		"-vf", fmt.Sprintf("scale='min(%d,iw)':-2", previewImageMaxWidth),
		"-frames:v", "1",
		"-q:v", "3",
		tmpPath,
	)
	if err := cmd.Run(); err != nil {
		return ""
	}
	if info, err := os.Stat(tmpPath); err != nil || info.Size() == 0 {
		return ""
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		return ""
	}
	return dstPath
}
