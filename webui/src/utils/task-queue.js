// 批量任务队列的纯逻辑：条目创建、状态文案、列表显隐、过期清理。
// 队列串行执行由 useMediaActions 的 processQueue 负责，这里只做可测的纯函数。

export const QUEUE_ACTIONS = [
    "mediainfo",
    "bdinfo",
    "download-shots",
    "output-links",
    "append-links",
    "rerender-jpg",
    "make-torrent",
    "contact-sheet",
];

export const QUEUE_ACTION_LABELS = {
    mediainfo: "MediaInfo",
    bdinfo: "BDInfo",
    "download-shots": "截图",
    "output-links": "图床链接",
    "append-links": "追加图床",
    "rerender-jpg": "重拍 JPG",
    "make-torrent": "种子",
    "contact-sheet": "合图",
};

export function queueFileName(sourcePath) {
    const parts = String(sourcePath || "").trim().replace(/\\/g, "/").split("/").filter(Boolean);
    return parts.pop() || "未命名";
}

let queueSeq = 0;
export function createQueueEntry({ action, sourcePath, spec = {}, now = Date.now() }) {
    queueSeq += 1;
    return {
        id: `q${now.toString(36)}-${queueSeq}-${Math.random().toString(36).slice(2, 8)}`,
        action,
        label: QUEUE_ACTION_LABELS[action] || action,
        sourcePath: String(sourcePath || ""),
        fileName: queueFileName(sourcePath),
        status: "queued", // queued | running | succeeded | failed | canceled
        jobId: "",
        createdAt: now,
        finishedAt: 0,
        error: "",
        spec,
    };
}

export function isQueueEntryActive(entry) {
    return entry?.status === "queued" || entry?.status === "running";
}

// 串行队列只能有一个运行中：刷新恢复时若出现多个 running（旧状态），
// 只保留最早一条，其余退回排队（保留 jobId，轮到时续轮询不重建任务）；
// running 但无 jobId 说明还没创建任务，同样退回排队。
export function normalizeQueueEntries(entries) {
    let runningSeen = false;
    return (entries || []).map((entry) => {
        if (entry?.status !== "running") return entry;
        if (!entry.jobId || runningSeen) return { ...entry, status: "queued" };
        runningSeen = true;
        return entry;
    });
}

// 下一个要执行的条目：严格按提交顺序取最早的未完成条目。
// 不能先取 queued 再取 running，否则刷新后排队任务会抢在运行中任务前面
// 被提交到后端，进度面板显示的是等待中的新任务（0%），看起来像卡住。
export function pickNextQueueEntry(entries) {
    return (entries || []).find(isQueueEntryActive) || null;
}

export function isQueueEntryFinished(entry) {
    return ["succeeded", "failed", "canceled"].includes(entry?.status);
}

// 只有一个条目时不显示列表：单个结果直接在下方结果面板显示，
// 列表只在批量（≥2 条）时出现，避免和结果面板重复。
export function shouldShowQueueList(entries) {
    return Array.isArray(entries) && entries.length > 1;
}

// 排队位置：前面还有几个未完成任务（运行中算 1 个）。非排队条目返回 0。
export function queuePosition(entries, entryId) {
    let ahead = 0;
    for (const entry of entries || []) {
        if (entry.id === entryId) {
            return entry.status === "queued" ? ahead : 0;
        }
        if (isQueueEntryActive(entry)) {
            ahead += 1;
        }
    }
    return 0;
}

export function queueStatusLabel(entries, entry) {
    switch (entry?.status) {
        case "queued": {
            const pos = queuePosition(entries, entry.id);
            return pos > 0 ? `排队中 · 前面 ${pos} 个` : "排队中";
        }
        case "running":
            return "运行中";
        case "succeeded":
            return "已完成";
        case "failed":
            return "失败";
        case "canceled":
            return "已取消";
        default:
            return "";
    }
}

// 同一视频同一操作已在排队/运行中时视为重复提交（防连点），
// append/rerender 每次内容不同，不去重。
export function findDuplicateQueueEntry(entries, action, sourcePath) {
    if (action === "append-links" || action === "rerender-jpg") {
        return null;
    }
    return (entries || []).find(
        (entry) => isQueueEntryActive(entry) && entry.action === action && entry.sourcePath === sourcePath,
    ) || null;
}

// 已完成条目保留 1 小时（与服务端结果保留期一致），过期清掉；
// 排队/运行中的条目永远保留，刷新后继续执行。
export function pruneQueueEntries(entries, now = Date.now(), ttlMs = 60 * 60 * 1000) {
    return (entries || []).filter((entry) => {
        if (!isQueueEntryFinished(entry)) return true;
        return entry.finishedAt > 0 && now - entry.finishedAt < ttlMs;
    });
}

export function normalizeQueueEntry(value) {
    if (!value || typeof value !== "object") return null;
    if (!QUEUE_ACTIONS.includes(value.action)) return null;
    if (typeof value.id !== "string" || value.id === "") return null;
    const status = ["queued", "running", "succeeded", "failed", "canceled"].includes(value.status)
        ? value.status
        : "queued";
    const sourcePath = typeof value.sourcePath === "string" ? value.sourcePath : "";
    return {
        id: value.id,
        action: value.action,
        label: QUEUE_ACTION_LABELS[value.action] || value.action,
        sourcePath,
        fileName: typeof value.fileName === "string" && value.fileName !== "" ? value.fileName : queueFileName(sourcePath),
        status,
        jobId: typeof value.jobId === "string" ? value.jobId : "",
        createdAt: Number(value.createdAt) || 0,
        finishedAt: Number(value.finishedAt) || 0,
        error: typeof value.error === "string" ? value.error : "",
        spec: value.spec && typeof value.spec === "object" ? value.spec : {},
    };
}
