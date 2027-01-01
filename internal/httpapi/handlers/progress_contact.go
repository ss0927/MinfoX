package handlers

import (
	"fmt"

	"minfo/internal/httpapi/transport"
)

// buildContactSheetTaskProgress 根据独立合图任务状态与日志推导进度，
// 与下载截图共用同一套进度条/ETA 展示。截帧占 0-90%，拼接/压缩占 90-100%。
func buildContactSheetTaskProgress(status string, count int, entries []transport.LogEntry) *transport.TaskProgress {
	running := estimateContactSheetRunningProgress(count, entries)
	switch status {
	case "succeeded":
		return progressSnapshot(100, "已完成", "合图已生成。", 0, 0, false)
	case "failed":
		return finalizeProgress(running, "已失败", "合图生成失败。", false)
	case "canceled":
		return finalizeProgress(running, "已取消", "合图任务已取消。", false)
	case "canceling":
		return progressSnapshot(maxFloat(progressPercent(running), 10), "正在停止", "合图任务取消中...", progressCurrent(running), progressTotal(running), true)
	case "running":
		return running
	case "pending":
		fallthrough
	default:
		return progressSnapshot(0, "等待开始", "合图任务已提交，等待执行。", 0, 0, true)
	}
}

func estimateContactSheetRunningProgress(count int, entries []transport.LogEntry) *transport.TaskProgress {
	state := parseScreenshotProgressState(entries)
	if state.contactMarker != nil {
		total := maxInt(state.contactMarker.total, maxInt(count, 1))
		current := clampInt(state.contactMarker.current, 0, total)
		detail := state.contactMarker.detail
		if detail == "" || detail == "正在截取合图帧。" {
			// 阶段文字显示在进度条下方，要具体到第几张，不用笼统说法。
			if current >= total {
				detail = "正在拼接合图。"
			} else {
				detail = fmt.Sprintf("正在截取第 %d/%d 张合图帧。", current+1, total)
			}
		}
		if current >= total {
			// 帧已截完，拼接/压缩阶段无细粒度进度，停在 92% 转圈。
			return progressSnapshot(92, "生成合图", detail, current, total, true)
		}
		percent := 5 + scaledProgress(current, total, 85)
		return progressSnapshot(percent, "生成合图", detail, current, total, current == 0)
	}
	// 还没开始截帧：场景检测选帧/准备阶段。
	return progressSnapshot(3, "生成合图", "正在准备合图（场景检测选帧）。", 0, maxInt(count, 0), true)
}
