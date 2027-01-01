// Package handlers 提供全局后台任务并发上限（Fork 新增）。
// 截图 / MediaInfo / BDInfo / 种子 / 合图任务共用同一信号量，同时只运行 1 个（串行，
// 避免小内存服务器被多个 4K 任务同时挤爆），超出的任务停留在 pending 状态排队等待，
// 排队期间被取消时 acquireJobSlot 立即返回 false，不占名额。

package handlers

import "context"

const maxConcurrentJobs = 1

var jobSlots = make(chan struct{}, maxConcurrentJobs)

// acquireJobSlot 阻塞等待一个运行名额；等待期间任务被取消则返回 false。
func acquireJobSlot(ctx context.Context) bool {
	select {
	case jobSlots <- struct{}{}:
		return true
	case <-ctx.Done():
		return false
	}
}

// tryAcquireJobSlot 非阻塞尝试获取运行名额；同步接口使用，名额已满立即返回 false，
// 由调用方返回明确错误，避免同步请求在 HTTP 层无限堆积排队。
func tryAcquireJobSlot() bool {
	select {
	case jobSlots <- struct{}{}:
		return true
	default:
		return false
	}
}

// releaseJobSlot 归还一个运行名额，唤醒排队中的下一个任务。
func releaseJobSlot() {
	<-jobSlots
}
