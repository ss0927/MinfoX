package handlers

import (
	"testing"

	"minfo/internal/httpapi/transport"
	"minfo/internal/taskprogress"
)

func TestBuildContactSheetTaskProgress(t *testing.T) {
	pending := buildContactSheetTaskProgress("pending", 20, nil)
	if pending.Stage != "等待开始" || !pending.Indeterminate {
		t.Fatalf("pending = %#v", pending)
	}

	running := buildContactSheetTaskProgress("running", 20, []transport.LogEntry{
		{Message: "开始生成合图。"},
		{Message: taskprogress.FormatStep(taskprogress.StageContact, 10, 20, "正在截取合图帧。")},
	})
	if running.Stage != "生成合图" || running.Current != 10 || running.Total != 20 {
		t.Fatalf("running = %#v", running)
	}
	if running.Percent < 40 || running.Percent > 55 {
		t.Fatalf("running percent = %v, want ~47.5", running.Percent)
	}
	if running.Detail != "正在截取第 11/20 张合图帧。" {
		t.Fatalf("running detail = %q", running.Detail)
	}

	stitching := buildContactSheetTaskProgress("running", 20, []transport.LogEntry{
		{Message: taskprogress.FormatStep(taskprogress.StageContact, 20, 20, "正在拼接合图。")},
	})
	if stitching.Percent != 92 || !stitching.Indeterminate {
		t.Fatalf("stitching = %#v", stitching)
	}

	done := buildContactSheetTaskProgress("succeeded", 20, nil)
	if done.Percent != 100 {
		t.Fatalf("done = %#v", done)
	}
}
