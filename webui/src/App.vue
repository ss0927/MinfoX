<template>
    <div class="grain"></div>
    <main class="shell">
        <NoticeToast :text="noticeText" :type="noticeType" />
        <AppHeader :version-label="versionLabel" :repo-url="repoUrl" />

        <section class="main-panel">
            <PathBrowser
                v-model:path="path"
                v-model:search-keyword="searchKeyword"
                :busy="false"
                :browser-dir="browserDir"
                :browser-error="browserError"
                :browser-loading="browserLoading"
                :can-navigate-up="canNavigateUp"
                :entries="filteredEntries"
                @navigate-up="navigateUp"
                @navigate-path="navigateToDirectory"
                @refresh="refreshBrowser"
                @enter-entry="handleEntryEnter"
                @open-entry="handleEntryDoubleClick"
            />

            <div class="panel-section">
                <div class="panel-section-header">
                    <button
                        class="config-section-header"
                        type="button"
                        :aria-expanded="configExpanded"
                        aria-controls="config-panel"
                        :aria-label="configExpanded ? '收起配置' : '展开配置'"
                        @click="configExpanded = !configExpanded"
                    >
                        <span class="config-section-title">配置</span>
                        <svg viewBox="0 0 24 24" aria-hidden="true" :class="{ expanded: configExpanded }">
                            <path d="M7.4 9.4 12 14l4.6-4.6L18 10.8l-6 6-6-6 1.4-1.4Z" />
                        </svg>
                    </button>
                </div>
                <Transition name="config-collapse">
                    <div id="config-panel" v-show="configExpanded" class="config-grid">
                        <div class="field">
                            <label class="field-label-muted">截图模式</label>
                            <ScreenshotVariantPicker v-model="screenshotVariant" :busy="false" />
                        </div>

                        <div class="field">
                            <label class="field-label-muted">BDInfo 输出</label>
                            <BDInfoOutputPicker v-model="bdinfoMode" :busy="false" />
                        </div>
                        <div class="field config-field-wide">
                            <label class="field-label-muted">像素宽高比 (SAR)</label>
                            <ScreenshotSizeModePicker v-model="screenshotSizeMode" :busy="false" />
                        </div>
                        <div class="field">
                            <label class="field-label-muted">字幕处理</label>
                            <ScreenshotSubtitleModePicker v-model="screenshotSubtitleMode" :busy="false" />
                        </div>
                        <div class="field">
                            <div class="field-label-with-help">
                                <label class="field-label-muted">HDR / DV 色彩空间转换</label>
                                <span
                                    class="field-help"
                                    tabindex="0"
                                    role="note"
                                    aria-label="查看 HDR / DV 色彩空间转换说明"
                                >
                                    <span class="field-help-trigger" aria-hidden="true">?</span>
                                    <span class="field-help-bubble">
                                        <strong>libplacebo</strong>：HDR / DV 处理更完整，色调映射通常更好，也更适合杜比视界场景<br />
                                        <strong>zscale</strong>：兼容性更好，但 HDR 处理相对保守，且无法正确应用杜比视界元数据，可能出现偏色或映射不准<br />
                                        <strong>禁用</strong>：不执行 HDR / DV 色调映射和色域映射
                                    </span>
                                </span>
                            </div>
                            <ScreenshotHDRProcessorPicker v-model="screenshotHDRProcessor" :busy="false" />
                        </div>
                        <div class="field">
                            <label for="screenshot-count" class="field-label-muted">截图数量</label>
                            <input
                                id="screenshot-count"
                                class="config-number-input"
                                type="number"
                                inputmode="numeric"
                                min="1"
                                max="10"
                                step="1"
                                :disabled="false"
                                :value="screenshotCountText"
                                @input="handleScreenshotCountInput"
                                @blur="handleScreenshotCountBlur"
                            />
                        </div>
                        <div class="field">
                            <label class="field-label-muted">附带合图</label>
                            <label class="contact-sheet-toggle">
                                <input type="checkbox" v-model="contactSheet" :disabled="false" />
                                <span>下载截图 / 图床链接时附带 {{ contactSheetCount }} 格合图</span>
                            </label>
                        </div>
                        <div class="field">
                            <label class="field-label-muted">合图格数</label>
                            <div class="domain-picker">
                                <button v-for="preset in contactCountPresets" :key="preset" type="button" class="ghost domain-option contact-count-option" :class="{ active: contactSheetCount === preset }" @click="selectContactCountPreset(preset)">{{ preset }} 格</button>
                            </div>
                            <p class="field-hint">格数越多截得越全，生成也越慢。</p>
                        </div>
                        <div class="field">
                            <label class="field-label-muted">图床</label>
                            <div class="domain-picker">
                                <button type="button" class="ghost domain-option" :class="{ active: imageHostProvider === 'pixhost' }" :disabled="false" @click="imageHostProvider = 'pixhost'">Pixhost</button>
                                <button type="button" class="ghost domain-option" :class="{ active: imageHostProvider === 'custom' }" :disabled="false" @click="imageHostProvider = 'custom'">自定义</button>
                            </div>
                        </div>
                        <div v-if="imageHostProvider === 'pixhost'" class="field">
                            <label class="field-label-muted">Pixhost 域名</label>
                            <PixhostDomainPicker v-model="pixhostDomain" :busy="false" />
                        </div>
                        <template v-else>
                            <div class="field config-field-wide">
                                <label for="custom-host-preset" class="field-label-muted">图床类型</label>
                                <select id="custom-host-preset" class="config-text-input config-select-input" :value="customImageHost.preset" :disabled="false" @change="handleImageHostPresetChange">
                                    <option v-for="(preset, name) in imageHostPresets" :key="name" :value="name">{{ preset.label }}</option>
                                </select>
                                <p class="field-hint">{{ imageHostPresets[customImageHost.preset]?.hint }}</p>
                            </div>
                            <div class="field config-field-wide">
                                <label for="custom-host-api-url" class="field-label-muted">自定义图床 API 地址</label>
                                <input id="custom-host-api-url" v-model="customImageHost.apiURL" class="config-text-input" type="text" inputmode="url" autocomplete="off" spellcheck="false" :placeholder="imageHostPresets[customImageHost.preset]?.apiPlaceholder" :disabled="false" />
                            </div>
                            <div class="field config-field-wide">
                                <label for="custom-host-key" class="field-label-muted">Key / Token（可空，仅存本机浏览器）</label>
                                <input id="custom-host-key" v-model="customImageHost.key" class="config-text-input" type="password" autocomplete="off" spellcheck="false" placeholder="图床后台生成的 key" :disabled="false" />
                            </div>
                            <template v-if="customImageHost.preset === 'generic'">
                                <div class="field">
                                    <label for="custom-host-file-field" class="field-label-muted">文件字段名</label>
                                    <input id="custom-host-file-field" v-model="customImageHost.fileField" class="config-text-input" type="text" autocomplete="off" spellcheck="false" placeholder="file" :disabled="false" />
                                </div>
                                <div class="field">
                                    <label class="field-label-muted">Key 传递方式</label>
                                    <div class="domain-picker">
                                        <button type="button" class="ghost domain-option" :class="{ active: customImageHost.keyMode === 'form' }" :disabled="false" @click="customImageHost.keyMode = 'form'">表单字段</button>
                                        <button type="button" class="ghost domain-option" :class="{ active: customImageHost.keyMode === 'bearer' }" :disabled="false" @click="customImageHost.keyMode = 'bearer'">Bearer</button>
                                    </div>
                                </div>
                                <div v-if="customImageHost.keyMode === 'form'" class="field">
                                    <label for="custom-host-key-field" class="field-label-muted">Key 字段名</label>
                                    <input id="custom-host-key-field" v-model="customImageHost.keyField" class="config-text-input" type="text" autocomplete="off" spellcheck="false" placeholder="key" :disabled="false" />
                                </div>
                                <div class="field config-field-wide">
                                    <label for="custom-host-url-path" class="field-label-muted">返回链接 JSON 路径（可空，自动探测）</label>
                                    <input id="custom-host-url-path" v-model="customImageHost.urlPath" class="config-text-input" type="text" autocomplete="off" spellcheck="false" placeholder="如 data.url" :disabled="false" />
                                </div>
                            </template>
                        </template>
                        <div class="field config-field-wide">
                            <label for="upload-proxy-url" class="field-label-muted">图床代理</label>
                            <input
                                id="upload-proxy-url"
                                v-model="uploadProxyURL"
                                class="config-text-input"
                                type="text"
                                inputmode="url"
                                autocomplete="off"
                                spellcheck="false"
                                placeholder="http://宿主机网关IP:7890"
                                :disabled="false"
                            />
                        </div>
                    </div>
                </Transition>
            </div>

            <div class="panel-section panel-section-actions">
                <div class="panel-section-header">
                    <label>操作</label>
                </div>
                <ActionButtons
                    :busy="busy"
                    :contact-sheet-busy="contactSheetBusy"
                    :active-action="activeAction"
                    :stopping-action="stoppingAction"
                    :has-input="hasInput"
                    :last-hints="lastTaskHints"
                    @view-last="viewLastTaskResult"
                    @mediainfo="runInfo('/api/mediainfo', 'MediaInfo', {}, 'mediainfo')"
                    @bdinfo="runInfo('/api/bdinfo', 'BDInfo', { bdinfo_mode: bdinfoMode }, 'bdinfo')"
                    @download-shots="downloadShots"
                    @output-links="outputShotLinks"
                    @make-torrent="torrentDialogOpen = true"
                    @contact-sheet="downloadContactSheet"
                    @stop-active="stopActiveTask"
                />
            </div>
        </section>

        <TaskQueuePanel
            v-if="showQueuePanel"
            :entries="taskQueue"
            :task-progress="taskProgress"
            :stopping="stoppingAction !== ''"
            @view="viewQueueEntry"
            @cancel-queued="cancelQueuedEntry"
            @stop-active="stopActiveTask"
            @remove="removeQueueEntry"
            @clear-finished="clearFinishedQueueEntries"
        />

        <TorrentDialog
            :open="torrentDialogOpen"
            :busy="busy && activeAction === 'make-torrent'"
            :task-progress="activeAction === 'make-torrent' ? taskProgress : null"
            :stopping="stoppingAction === 'make-torrent'"
            :target-path="path"
            :initial-options="torrentOptions"
            @close="torrentDialogOpen = false"
            @stop-active="stopActiveTask"
            @submit="handleTorrentSubmit"
        />

        <OutputPanel
            v-if="showOutputPanel"
            :busy="busy || contactSheetBusy"
            :copy-output-label="copyOutputLabel"
            :output-text="outputText"
            :status-message="statusMessage"
            :task-progress="taskProgress"
            @copy="copyOutputText"
            @download="downloadOutputText"
            @clear="clearOutputText"
        />

        <div v-if="downloadChoiceOpen" class="result-choice-overlay" role="dialog" aria-modal="true">
            <div class="result-choice-dialog">
                <p>之前的截图还在（{{ resultFinishedLabel }}），查看还是重新截图？</p>
                <div class="result-choice-actions">
                    <button class="ghost output-toolbar-btn" type="button" @click="viewRetainedResult">查看</button>
                    <button class="ghost output-toolbar-btn" type="button" @click="reshootRetainedResult">重新截图</button>
                    <button class="ghost output-toolbar-btn" type="button" @click="cancelDownloadChoice">取消</button>
                </div>
            </div>
        </div>

        <ResultPreviewPanel
            v-if="showResultPanel"
            :busy="false"
            :items="resultItems"
            :zip-url="resultZipURL"
            :finished-label="resultFinishedLabel"
            :expired="resultExpired"
            @clear="clearScreenshotResultPanel"
        />

        <ContactSheetPanel
            v-if="showContactSheetPanel"
            :busy="false"
            :preview-url="contactSheetPreviewURL"
            :full-url="contactSheetFullURL"
            :download-url="contactSheetDownloadURL"
            :filename="contactSheetFilename"
            :file-size="contactSheetFileSize"
            :finished-label="contactSheetFinishedLabel"
            @clear="clearContactSheetPanel"
        />

        <ImageLinksPanel
            v-if="showImageLinksPanel"
            :busy="busy"
            :active-action="activeAction"
            :stopping-action="stoppingAction"
            :copy-links-label="copyLinksLabel"
            :copy-b-b-code-label="copyBBCodeLabel"
            :link-status-text="linkStatusText"
            :link-items="linkItems"
            :downloading-original-ids="downloadingOriginalIds"
            :task-progress="taskProgress"
            @append-links="appendShotLinks"
            @stop-active="stopActiveTask"
            @copy-links="copyLinks"
            @copy-bbcode="copyBBCode"
            @copy-link="copyLinkItem"
            @clear="clearLinkItems"
            @remove-link="removeLink"
            @rerender-jpg="rerenderLossyLinkAsJPG"
            @download-original="downloadLosslessOriginal"
        />

    </main>
</template>

<script setup>
import { computed, ref, watch } from "vue";
import ActionButtons from "./components/ActionButtons.vue";
import AppHeader from "./components/AppHeader.vue";
import BDInfoOutputPicker from "./components/BDInfoOutputPicker.vue";
import ContactSheetPanel from "./components/ContactSheetPanel.vue";
import ImageLinksPanel from "./components/ImageLinksPanel.vue";
import NoticeToast from "./components/NoticeToast.vue";
import OutputPanel from "./components/OutputPanel.vue";
import PathBrowser from "./components/PathBrowser.vue";
import ResultPreviewPanel from "./components/ResultPreviewPanel.vue";
import PixhostDomainPicker from "./components/PixhostDomainPicker.vue";
import ScreenshotHDRProcessorPicker from "./components/ScreenshotHDRProcessorPicker.vue";
import ScreenshotSizeModePicker from "./components/ScreenshotSizeModePicker.vue";
import ScreenshotSubtitleModePicker from "./components/ScreenshotSubtitleModePicker.vue";
import ScreenshotVariantPicker from "./components/ScreenshotVariantPicker.vue";
import TorrentDialog from "./components/TorrentDialog.vue";
import TaskQueuePanel from "./components/TaskQueuePanel.vue";
import { useMediaActions } from "./composables/useMediaActions";
import { usePathBrowser } from "./composables/usePathBrowser";
import { CONTACT_SHEET_COUNT_PRESETS, loadAppState, normalizeContactSheetCount, saveAppState } from "./utils/storage";
import { IMAGE_HOST_PRESETS, applyImageHostPreset } from "./utils/image-host-presets";

const repoUrl = "https://github.com/ss0927/MinfoX";
const appVersion = `${import.meta.env.VITE_APP_VERSION || "dev"}`.trim() || "dev";
const versionLabel = /^\d/.test(appVersion) ? `v${appVersion}` : appVersion;

const persistedState = loadAppState();
const screenshotVariant = ref(persistedState.screenshotVariant);
const screenshotSubtitleMode = ref(persistedState.screenshotSubtitleMode);
const screenshotHDRProcessor = ref(persistedState.screenshotHDRProcessor);
const screenshotSizeMode = ref(persistedState.screenshotSizeMode);
const screenshotCount = ref(persistedState.screenshotCount);
const screenshotCountText = ref(`${persistedState.screenshotCount}`);
const contactSheet = ref(persistedState.contactSheet !== false);
const contactSheetCount = ref(normalizeContactSheetCount(persistedState.contactSheetCount));
const contactCountPresets = CONTACT_SHEET_COUNT_PRESETS;
const selectContactCountPreset = (preset) => {
    contactSheetCount.value = normalizeContactSheetCount(preset);
};
const pixhostDomain = ref(persistedState.pixhostDomain);
const imageHostProvider = ref(persistedState.imageHostProvider);
const customImageHost = ref({ ...persistedState.customImageHost });
const imageHostPresets = IMAGE_HOST_PRESETS;
const handleImageHostPresetChange = (event) => {
    customImageHost.value = applyImageHostPreset(customImageHost.value, event?.target?.value);
};
const uploadProxyURL = ref(persistedState.uploadProxyURL);
const bdinfoMode = ref(persistedState.bdinfoMode);
const configExpanded = ref(persistedState.configExpanded);
const torrentDialogOpen = ref(false);
const torrentOptions = ref(persistedState.torrentOptions);
const pathBrowser = usePathBrowser({
    initialPath: persistedState.path,
    initialBrowserDir: persistedState.browserDir,
});
const mediaActions = useMediaActions(
    pathBrowser.path,
    screenshotVariant,
    screenshotSubtitleMode,
    screenshotHDRProcessor,
    screenshotSizeMode,
    screenshotCount,
    pixhostDomain,
    uploadProxyURL,
    pathBrowser.hasInput,
    contactSheet,
    imageHostProvider,
    customImageHost,
    contactSheetCount,
);

const clampScreenshotCount = (value) => {
    const parsed = Number.parseInt(`${value ?? ""}`.trim(), 10);
    if (!Number.isFinite(parsed)) {
        return 4;
    }
    return Math.min(10, Math.max(1, parsed));
};

const handleScreenshotCountInput = (event) => {
    // 输入过程中不钳制，允许自由编辑（清空、改数字），失焦时再规范化。
    screenshotCountText.value = event?.target?.value ?? "";
    const parsed = Number.parseInt(screenshotCountText.value.trim(), 10);
    if (Number.isFinite(parsed)) {
        screenshotCount.value = Math.min(10, Math.max(1, parsed));
    }
};

const handleScreenshotCountBlur = (event) => {
    const nextValue = clampScreenshotCount(event?.target?.value || screenshotCount.value);
    screenshotCount.value = nextValue;
    screenshotCountText.value = `${nextValue}`;
    if (event?.target) {
        event.target.value = `${nextValue}`;
    }
};

const {
    path,
    searchKeyword,
    browserDir,
    browserError,
    browserLoading,
    canNavigateUp,
    filteredEntries,
    hasInput,
    navigateUp,
    navigateToDirectory,
    refreshBrowser,
    handleEntryEnter,
    handleEntryDoubleClick,
} = pathBrowser;

const {
    outputText,
    linkItems,
    downloadingOriginalIds,
    busy,
    activeAction,
    stoppingAction,
    taskProgress,
    noticeText,
    noticeType,
    linkStatusText,
    copyOutputLabel,
    copyLinksLabel,
    copyBBCodeLabel,
    statusMessage,
    showOutputPanel,
    showImageLinksPanel,
    resultItems,
    resultZipURL,
    resultFinishedAt,
    resultExpired,
    showResultPanel,
    hasRetainedResult,
    downloadChoiceOpen,
    viewRetainedResult,
    reshootRetainedResult,
    cancelDownloadChoice,
    clearScreenshotResultPanel,
    lastTaskHints,
    viewLastTaskResult,
    contactSheetBusy,
    contactSheetPreviewURL,
    contactSheetFullURL,
    contactSheetDownloadURL,
    contactSheetFilename,
    contactSheetFileSize,
    contactSheetFinishedAt,
    showContactSheetPanel,
    downloadContactSheet,
    clearContactSheetPanel,
    taskQueue,
    showQueuePanel,
    viewQueueEntry,
    cancelQueuedEntry,
    removeQueueEntry,
    clearFinishedQueueEntries,
    runInfo,
    downloadShots,
    outputShotLinks,
    makeTorrent,
    appendShotLinks,
    stopActiveTask,
    clearOutputText,
    clearLinkItems,
    copyOutputText,
    downloadOutputText,
    copyLinks,
    copyBBCode,
    copyLinkItem,
    removeLink,
    rerenderLossyLinkAsJPG,
    downloadLosslessOriginal,
} = mediaActions;


const resultFinishedLabel = computed(() => {
    if (!resultFinishedAt.value) return "";
    return new Date(resultFinishedAt.value).toLocaleString("zh-CN", { hour12: false });
});

const contactSheetFinishedLabel = computed(() => {
    if (!contactSheetFinishedAt.value) return "";
    return new Date(contactSheetFinishedAt.value).toLocaleString("zh-CN", { hour12: false });
});

const handleTorrentSubmit = async (options) => {
    torrentOptions.value = options;
    const ok = await makeTorrent(options);
    if (ok) {
        torrentDialogOpen.value = false;
    }
};

watch(
    [path, browserDir, screenshotVariant, screenshotSubtitleMode, screenshotHDRProcessor, screenshotSizeMode, screenshotCount, contactSheet, contactSheetCount, pixhostDomain, imageHostProvider, customImageHost, uploadProxyURL, configExpanded, bdinfoMode, torrentOptions],
    ([nextPath, nextBrowserDir, nextVariant, nextSubtitleMode, nextHDRProcessor, nextSizeMode, nextScreenshotCount, nextContactSheet, nextContactSheetCount, nextPixhostDomain, nextImageHostProvider, nextCustomImageHost, nextUploadProxyURL, nextConfigExpanded, nextBDInfoMode, nextTorrentOptions]) => {
        saveAppState({
            path: nextPath,
            browserDir: nextBrowserDir,
            screenshotVariant: nextVariant,
            screenshotSubtitleMode: nextSubtitleMode,
            screenshotHDRProcessor: nextHDRProcessor,
            screenshotSizeMode: nextSizeMode,
            screenshotCount: nextScreenshotCount,
            contactSheet: nextContactSheet,
            contactSheetCount: nextContactSheetCount,
            pixhostDomain: nextPixhostDomain,
            imageHostProvider: nextImageHostProvider,
            customImageHost: nextCustomImageHost,
            uploadProxyURL: nextUploadProxyURL,
            configExpanded: nextConfigExpanded,
            bdinfoMode: nextBDInfoMode,
            torrentOptions: nextTorrentOptions,
        });
    },
    { deep: true, immediate: true },
);
</script>

<style scoped>
.domain-picker { display: flex; flex-wrap: wrap; gap: 10px; }
.domain-option { min-width: 108px; border-color: rgba(33, 50, 60, 0.16); background: rgba(255, 255, 255, 0.88); color: var(--muted); font-weight: 500; box-shadow: none; }
.contact-count-option { min-width: 76px; }
.domain-option.active { background: rgba(47, 111, 109, 0.1); color: var(--accent); border-color: rgba(47, 111, 109, 0.42); font-weight: 700; }
.grain {
    position: fixed;
    inset: 0;
    pointer-events: none;
    opacity: 0.4;
    background-image: url("data:image/svg+xml;utf8,<svg xmlns='http://www.w3.org/2000/svg' width='120' height='120' viewBox='0 0 120 120'><filter id='n'><feTurbulence type='fractalNoise' baseFrequency='0.9' numOctaves='2'/></filter><rect width='120' height='120' filter='url(%23n)' opacity='0.08'/></svg>");
}

.shell {
    width: 100%;
    max-width: 1100px;
    margin: 0 auto;
    padding: 14px 32px 56px;
    display: grid;
    grid-template-columns: minmax(0, 1fr);
    gap: 20px;
}

.main-panel {
    position: relative;
    z-index: 1;
    padding: 24px;
    border: 1px solid rgba(33, 50, 60, 0.07);
    border-radius: 20px;
    background: var(--panel);
    box-shadow: var(--shadow);
    animation: main-panel-rise 0.6s ease both;
}

.panel-section {
    display: grid;
    gap: 16px;
}

.panel-section + .panel-section {
    margin-top: 28px;
    padding-top: 8px;
}

.panel-section-header {
    display: grid;
    gap: 0;
}

.config-section-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 12px;
    width: 100%;
    padding: 8px 10px;
    margin: -8px -10px;
    border: none;
    border-radius: 12px;
    background: transparent;
    color: inherit;
    box-shadow: none;
    cursor: pointer;
    transition:
        background 0.16s ease,
        color 0.16s ease;
}

.config-section-header:hover {
    background: rgba(47, 111, 109, 0.06);
    transform: none;
}

.config-section-header:focus-visible {
    outline: 2px solid rgba(47, 111, 109, 0.26);
    outline-offset: 2px;
}

.contact-sheet-toggle {
    display: inline-flex;
    align-items: center;
    gap: 8px;
    min-height: 38px;
    font-size: 0.92rem;
    cursor: pointer;
}
.contact-sheet-toggle input {
    width: 17px;
    height: 17px;
    accent-color: var(--accent);
    cursor: pointer;
}
.config-section-title {
    font-size: 1.02rem;
    font-weight: 700;
    text-align: left;
}

.config-section-header svg {
    width: 18px;
    height: 18px;
    fill: currentColor;
    transition: transform 0.16s ease;
}

.config-section-header svg.expanded {
    transform: rotate(180deg);
}

.config-grid {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 18px 20px;
    padding: 18px;
    border-radius: 16px;
    background: #f9fafb;
    border: 1px solid rgba(33, 50, 60, 0.08);
}

.config-grid .field {
    margin-bottom: 0;
}

.config-collapse-enter-active,
.config-collapse-leave-active {
    max-height: 760px;
    overflow: hidden;
    transform-origin: top;
    transition:
        max-height 0.22s ease,
        opacity 0.18s ease,
        transform 0.22s ease,
        padding-top 0.22s ease,
        padding-bottom 0.22s ease,
        border-top-width 0.22s ease,
        border-bottom-width 0.22s ease;
}

.config-collapse-enter-from,
.config-collapse-leave-to {
    max-height: 0;
    padding-top: 0;
    padding-bottom: 0;
    border-top-width: 0;
    border-bottom-width: 0;
    opacity: 0;
    transform: translateY(-4px);
}

.config-field-wide {
    grid-column: 1 / -1;
}

.config-text-input {
    width: 100%;
    min-width: 0;
    min-height: 38px;
    padding: 9px 12px;
    font-family: var(--font-mono);
}

.config-number-input {
    width: 96px;
}

.config-select-input {
    font-family: inherit;
}

.field-hint {
    margin: 6px 0 0;
    font-size: 0.85rem;
    color: var(--muted);
}

.panel-section-actions :deep(.actions) {
    padding: 16px 18px;
    border-radius: 16px;
    background: rgba(47, 111, 109, 0.04);
    border: 1px solid rgba(47, 111, 109, 0.12);
}

.field-label-muted {
    font-weight: 600;
    font-size: 0.9rem;
    color: var(--muted);
}

.field-label-with-help {
    display: inline-flex;
    align-items: center;
    gap: 8px;
}

.field-help {
    position: relative;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    outline: none;
}

.field-help-trigger {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 18px;
    height: 18px;
    border-radius: 999px;
    border: 1px solid rgba(47, 111, 109, 0.35);
    background: rgba(47, 111, 109, 0.08);
    color: var(--accent);
    font-size: 0.75rem;
    font-weight: 700;
    line-height: 1;
    cursor: help;
    transition: background 0.15s ease, transform 0.15s ease;
}

.field-help:hover .field-help-trigger,
.field-help:focus .field-help-trigger,
.field-help:focus-within .field-help-trigger {
    background: rgba(47, 111, 109, 0.16);
    transform: translateY(-1px);
}

.field-help-bubble {
    position: absolute;
    top: calc(100% + 10px);
    left: 0;
    z-index: 20;
    width: min(320px, calc(100vw - 88px));
    padding: 10px 12px;
    border-radius: 12px;
    background: rgba(27, 31, 34, 0.96);
    color: rgba(255, 255, 255, 0.92);
    font-size: 0.8rem;
    font-weight: 400;
    line-height: 1.55;
    box-shadow: 0 12px 28px rgba(14, 22, 30, 0.24);
    opacity: 0;
    pointer-events: none;
    transform: translateY(-4px);
    transition: opacity 0.16s ease, transform 0.16s ease;
}

.field-help-bubble::before {
    content: "";
    position: absolute;
    top: -6px;
    left: 10px;
    width: 12px;
    height: 12px;
    background: rgba(27, 31, 34, 0.96);
    transform: rotate(45deg);
}

.field-help:hover .field-help-bubble,
.field-help:focus .field-help-bubble,
.field-help:focus-within .field-help-bubble {
    opacity: 1;
    transform: translateY(0);
}

.field-help-bubble strong {
    color: #ffffff;
}

@keyframes main-panel-rise {
    from {
        opacity: 0;
        transform: translateY(16px);
    }

    to {
        opacity: 1;
        transform: translateY(0);
    }
}

@media (max-width: 900px) {
    .shell {
        max-width: 100%;
        padding: 12px 12px 44px;
    }

    .main-panel {
        min-width: 0;
        padding: 16px;
    }

    .config-grid {
        grid-template-columns: 1fr;
    }
}
.result-hint-bar {
    display: flex;
    align-items: center;
    gap: 12px;
    flex-wrap: wrap;
    padding: 12px 16px;
    border: 1px solid rgba(33, 50, 60, 0.07);
    border-radius: 16px;
    background: var(--panel);
    box-shadow: var(--shadow);
}

.result-choice-overlay {
    position: fixed;
    inset: 0;
    z-index: 50;
    display: grid;
    place-items: center;
    background: rgba(20, 28, 32, 0.45);
}

.result-choice-dialog {
    background: var(--panel);
    border-radius: 16px;
    padding: 24px;
    max-width: min(420px, 90vw);
    box-shadow: var(--shadow);
}

.result-choice-actions {
    display: flex;
    gap: 8px;
    flex-wrap: wrap;
    margin-top: 16px;
}
</style>
