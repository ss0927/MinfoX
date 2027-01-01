<template>
    <section class="output-panel contact-sheet-panel">
        <div class="output-header">
            <h2>合图</h2>
            <div class="output-actions">
                <a v-if="downloadUrl" class="ghost output-toolbar-btn contact-sheet-download" :href="downloadUrl">下载合图</a>
                <button class="ghost output-toolbar-btn output-toolbar-btn-danger" type="button" :disabled="busy" @click="$emit('clear')">清空</button>
            </div>
        </div>
        <div class="output-body">
            <p v-if="finishedLabel" class="contact-sheet-finished-label">上次合图 · {{ finishedLabel }}（保留 1 小时）</p>
            <a class="contact-sheet-preview" :class="{ 'is-loading': !loaded && !failed }" :href="fullUrl || previewUrl" target="_blank" rel="noreferrer noopener">
                <img v-show="!failed" :src="displayUrl" :alt="filename || '合图'" decoding="async" @load="loaded = true" @error="failed = true" />
                <span v-if="!loaded && !failed" class="contact-sheet-preview-state">预览加载中…</span>
                <span v-if="failed" class="contact-sheet-preview-state">预览加载失败，点击查看原图</span>
            </a>
            <button v-if="failed" class="ghost output-toolbar-btn contact-sheet-retry" type="button" @click="retry">重新加载预览</button>
            <p v-if="filename || fileSizeLabel" class="contact-sheet-filename" :title="filename">{{ filename }}<span v-if="fileSizeLabel" class="contact-sheet-file-size">{{ filename ? " · " : "" }}{{ fileSizeLabel }}</span></p>
        </div>
    </section>
</template>

<script setup>
import { computed, ref, watch } from "vue";
import { formatFileSize } from "../utils/path-browser";

const props = defineProps({
    busy: { type: Boolean, default: false },
    previewUrl: { type: String, required: true },
    fullUrl: { type: String, default: "" },
    downloadUrl: { type: String, default: "" },
    filename: { type: String, default: "" },
    fileSize: { type: Number, default: 0 },
    finishedLabel: { type: String, default: "" },
});

const fileSizeLabel = computed(() => formatFileSize(props.fileSize));

// 预览图加载状态：原图很大时页面里可能长时间空白，给占位提示；
// 失败可重试（加参数绕过坏缓存），点击始终打开原图。
const loaded = ref(false);
const failed = ref(false);
const retryCount = ref(0);
const displayUrl = computed(() => {
    if (retryCount.value === 0) return props.previewUrl;
    return props.previewUrl + (props.previewUrl.includes("?") ? "&" : "?") + "retry=" + retryCount.value;
});
watch(() => props.previewUrl, () => {
    loaded.value = false;
    failed.value = false;
    retryCount.value = 0;
});
const retry = () => {
    failed.value = false;
    loaded.value = false;
    retryCount.value += 1;
};

defineEmits(["clear"]);
</script>

<style scoped>
.output-panel {
    position: relative;
    z-index: 0;
    padding: 24px;
    border: 1px solid rgba(33, 50, 60, 0.07);
    border-radius: 20px;
    background: var(--panel);
    box-shadow: var(--shadow);
    animation: output-panel-rise 0.6s ease 0.08s both;
}
.output-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    margin-bottom: 12px;
    gap: 16px;
}
.output-actions {
    display: flex;
    gap: 8px;
    align-items: center;
}
.output-header h2 {
    margin: 0;
    font-family: var(--font-display);
}
.output-body {
    display: grid;
    gap: 12px;
}
.output-toolbar-btn {
    border-radius: 8px;
    padding: 10px 14px;
    background: rgba(255, 255, 255, 0.78);
    border-color: rgba(47, 111, 109, 0.24);
    color: var(--accent);
}
.output-toolbar-btn:hover {
    background: rgba(47, 111, 109, 0.08);
    border-color: rgba(47, 111, 109, 0.36);
    color: #245f5d;
}
.output-toolbar-btn.output-toolbar-btn-danger:hover:not(:disabled),
.output-toolbar-btn.output-toolbar-btn-danger:focus-visible:not(:disabled) {
    background: #fef2f2;
    border-color: #f87171;
    color: #dc2626;
}
.contact-sheet-download {
    text-align: center;
    text-decoration: none;
}
.contact-sheet-finished-label {
    margin: 0;
    color: var(--muted);
    font-size: 0.85rem;
}
.contact-sheet-preview {
    display: block;
    position: relative;
    overflow: hidden;
    border-radius: 14px;
    background: rgba(24, 30, 34, 0.96);
    /* 加载前先占住合图大致比例（4 列 × 5 行），避免空白塌陷看不出在加载。 */
    aspect-ratio: 1.42;
}
.contact-sheet-preview img {
    width: 100%;
    height: 100%;
    object-fit: contain;
}
.contact-sheet-preview-state {
    position: absolute;
    inset: 0;
    display: grid;
    place-items: center;
    color: rgba(255, 255, 255, 0.85);
    font-size: 0.9rem;
    pointer-events: none;
}
.contact-sheet-retry {
    justify-self: start;
}
.contact-sheet-preview img { display: block; max-width: 100%; }
.contact-sheet-file-size {
    font-weight: 400;
    color: var(--muted);
    white-space: nowrap;
}
.contact-sheet-filename {
    margin: 0;
    font-size: 0.9rem;
    font-weight: 600;
    color: var(--ink);
    word-break: break-all;
}
@media (max-width: 900px) {
    .output-panel { padding: 16px; }
    .output-header { align-items: flex-start; flex-direction: column; }
    .output-actions { width: 100%; flex-wrap: wrap; }
}
@keyframes output-panel-rise { from { opacity: 0; transform: translateY(16px); } to { opacity: 1; transform: translateY(0); } }
</style>
