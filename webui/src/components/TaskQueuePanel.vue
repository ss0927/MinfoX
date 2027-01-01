<template>
    <section class="queue-panel" aria-label="任务队列">
        <div class="queue-header">
            <h2>任务队列</h2>
            <span class="queue-summary">{{ summary }}</span>
            <button
                v-if="hasFinished"
                class="ghost queue-clear-btn"
                type="button"
                @click="$emit('clear-finished')"
            >
                清除已完成
            </button>
        </div>
        <ul class="queue-list">
            <li
                v-for="entry in entries"
                :key="entry.id"
                class="queue-row"
                :class="[`is-${entry.status}`, { clickable: entry.status === 'succeeded' }]"
                @click="entry.status === 'succeeded' && $emit('view', entry.id)"
            >
                <span class="queue-status-dot" aria-hidden="true"></span>
                <div class="queue-main">
                    <div class="queue-title">
                        <span class="queue-kind">{{ entry.label }}</span>
                        <span class="queue-file" :title="entry.sourcePath">{{ entry.fileName }}</span>
                    </div>
                    <div class="queue-meta">
                        <span>{{ formatTime(entry.finishedAt || entry.createdAt) }}</span>
                        <span class="queue-status">{{ statusLabel(entry) }}<template v-if="entry.status === 'running' && progressText"> · {{ progressText }}</template></span>
                        <span v-if="entry.status === 'failed' && entry.error" class="queue-error">{{ entry.error }}</span>
                    </div>
                </div>
                <div class="queue-actions" @click.stop>
                    <button
                        v-if="entry.status === 'succeeded'"
                        class="ghost queue-btn"
                        type="button"
                        @click="$emit('view', entry.id)"
                    >
                        查看
                    </button>
                    <button
                        v-else-if="entry.status === 'queued'"
                        class="ghost queue-btn"
                        type="button"
                        @click="$emit('cancel-queued', entry.id)"
                    >
                        取消
                    </button>
                    <button
                        v-else-if="entry.status === 'running'"
                        class="ghost queue-btn queue-btn-stop"
                        type="button"
                        :disabled="stopping"
                        @click="$emit('stop-active')"
                    >
                        {{ stopping ? "停止中..." : "停止" }}
                    </button>
                    <button
                        v-else
                        class="ghost queue-btn"
                        type="button"
                        aria-label="移除这条记录"
                        @click="$emit('remove', entry.id)"
                    >
                        移除
                    </button>
                </div>
            </li>
        </ul>
        <p class="queue-hint">点已完成的条目查看它的截图 / 合图 / 图床链接，结果保留 1 小时。</p>
    </section>
</template>

<script setup>
import { computed } from "vue";
import { isQueueEntryFinished, queueStatusLabel } from "../utils/task-queue";

const props = defineProps({
    entries: { type: Array, required: true },
    stopping: { type: Boolean, default: false },
    taskProgress: { type: Object, default: null },
});

defineEmits(["view", "cancel-queued", "stop-active", "remove", "clear-finished"]);

const hasFinished = computed(() => props.entries.some(isQueueEntryFinished));
const summary = computed(() => {
    const running = props.entries.filter((e) => e.status === "running").length;
    const queued = props.entries.filter((e) => e.status === "queued").length;
    const done = props.entries.filter((e) => e.status === "succeeded").length;
    const parts = [];
    if (running) parts.push(`${running} 运行中`);
    if (queued) parts.push(`${queued} 排队`);
    if (done) parts.push(`${done} 已完成`);
    return parts.join(" · ");
});

const statusLabel = (entry) => queueStatusLabel(props.entries, entry);
const progressText = computed(() => {
    const p = props.taskProgress;
    if (!p) return "";
    const percent = Math.min(100, Math.max(0, Number(p.percent) || 0));
    const stage = typeof p.stage === "string" ? p.stage.trim() : "";
    return stage ? `${stage} ${Math.round(percent)}%` : `${Math.round(percent)}%`;
});
const formatTime = (ts) => {
    if (!ts) return "";
    return new Date(ts).toLocaleTimeString("zh-CN", { hour12: false, hour: "2-digit", minute: "2-digit" });
};
</script>

<style scoped>
.queue-panel {
    position: relative;
    z-index: 1;
    padding: 18px 20px;
    border: 1px solid rgba(33, 50, 60, 0.07);
    border-radius: 20px;
    background: var(--panel);
    box-shadow: var(--shadow);
    min-width: 0;
}

.queue-header {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
    margin-bottom: 12px;
}

.queue-header h2 {
    margin: 0;
    font-size: 1.05rem;
}

.queue-summary {
    color: var(--muted);
    font-size: 0.85rem;
}

.queue-clear-btn {
    margin-left: auto;
    padding: 6px 12px;
    border-radius: 999px;
    font-size: 0.82rem;
}

.queue-list {
    list-style: none;
    margin: 0;
    padding: 0;
    display: grid;
    gap: 8px;
}

.queue-row {
    display: flex;
    align-items: center;
    gap: 12px;
    min-width: 0;
    padding: 12px 14px;
    border: 1px solid rgba(33, 50, 60, 0.09);
    border-radius: 14px;
    background: rgba(255, 255, 255, 0.72);
}

.queue-row.clickable {
    cursor: pointer;
}

.queue-row.clickable:hover {
    border-color: rgba(47, 111, 109, 0.35);
    background: rgba(47, 111, 109, 0.06);
}

.queue-row.is-running {
    border-color: rgba(47, 111, 109, 0.4);
}

.queue-status-dot {
    flex: 0 0 auto;
    width: 10px;
    height: 10px;
    border-radius: 999px;
    background: #b9c2c9;
}

.is-running .queue-status-dot {
    background: var(--accent);
    animation: queue-pulse 1.2s ease-in-out infinite;
}

.is-succeeded .queue-status-dot {
    background: #3d9970;
}

.is-failed .queue-status-dot {
    background: #c0504d;
}

.is-canceled .queue-status-dot {
    background: #d8b25c;
}

@keyframes queue-pulse {
    0%, 100% { opacity: 1; transform: scale(1); }
    50% { opacity: 0.45; transform: scale(0.8); }
}

.queue-main {
    flex: 1;
    min-width: 0;
    display: grid;
    gap: 3px;
}

.queue-title {
    display: flex;
    align-items: baseline;
    gap: 8px;
    min-width: 0;
}

.queue-kind {
    flex: 0 0 auto;
    padding: 1px 8px;
    border-radius: 999px;
    background: rgba(47, 111, 109, 0.1);
    color: var(--accent);
    font-size: 0.78rem;
    font-weight: 700;
    white-space: nowrap;
}

.queue-file {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-weight: 600;
    font-size: 0.92rem;
}

.queue-meta {
    display: flex;
    gap: 10px;
    flex-wrap: wrap;
    color: var(--muted);
    font-size: 0.8rem;
    font-variant-numeric: tabular-nums;
}

.queue-error {
    color: #8f2f2f;
    word-break: break-all;
}

.queue-actions {
    flex: 0 0 auto;
}

.queue-btn {
    padding: 7px 14px;
    border-radius: 999px;
    font-size: 0.85rem;
    white-space: nowrap;
}

.queue-btn-stop {
    background: #9b3734;
    border-color: #9b3734;
    color: #fff;
}

.queue-hint {
    margin: 12px 0 0;
    color: var(--muted);
    font-size: 0.8rem;
}

@media (max-width: 900px) {
    .queue-panel {
        padding: 16px 14px;
    }

    .queue-row {
        padding: 11px 12px;
        gap: 10px;
    }

    .queue-clear-btn {
        margin-left: 0;
    }
}
</style>
