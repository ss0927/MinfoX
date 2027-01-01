import { computed, onUnmounted, ref, watch } from "vue";
import {
    cancelContactSheetJob,
    cancelInfoJob,
    cancelScreenshotJob,
    cancelTorrentJob,
    clearScreenshotResult,
    createContactSheetJob,
    createInfoJob,
    createScreenshotJob,
    createTorrentJob,
    downloadOriginalPNG,
    fetchContactSheetJob,
    fetchInfoJob,
    fetchScreenshotJob,
    fetchTorrentJob,
    startPreparedDownload,
} from "../api/media";
import { clearActiveTask, clearLastTaskResult, clearLastZipResult, loadActiveTask, loadLastTaskResults, loadLastZipResult, loadTaskQueue, saveActiveTask, saveLastTaskResult, saveLastZipResult, saveTaskQueue } from "../utils/storage";
import { createQueueEntry, findDuplicateQueueEntry, isQueueEntryActive, isQueueEntryFinished, normalizeQueueEntries, pickNextQueueEntry, pruneQueueEntries, shouldShowQueueList } from "../utils/task-queue";
import { buildBBCodeText, buildCopyText, buildLinkText, copyText, extractDirectLinks, mergeOutputLinks } from "../utils/output";
import { fetchJobWithRetry, shouldClearActiveTask, waitForAsyncJob as pollAsyncJob } from "../utils/async-job";

export function useMediaActions(path, screenshotVariant, screenshotSubtitleMode, screenshotHDRProcessor, screenshotSizeMode, screenshotCount, pixhostDomain, uploadProxyURL, hasInput, contactSheet, imageHostProvider, customImageHost, contactSheetCount) {
    const outputText = ref("");
    const linkItems = ref([]);
    const downloadingOriginalIds = ref([]);
    const busy = ref(false);
    const activeAction = ref("");
    const activePanel = ref("");
    const activeTask = ref(null);
    const statusMessage = ref("");
    const taskProgress = ref(null);
    const stoppingAction = ref("");
    const linkStatusText = ref("");
    const copyOutputStatus = ref("");
    const resultItems = ref([]);
    const resultZipURL = ref("");
    const resultFinishedAt = ref(0);
    const resultExpired = ref(false);
    const resultJobId = ref("");
    const resultSourcePath = ref("");
    const resultPanelVisible = ref(false);
    const downloadChoiceOpen = ref(false);
    const contactSheetBusy = ref(false);
    const contactSheetPreviewURL = ref("");
    const contactSheetFullURL = ref("");
    const contactSheetDownloadURL = ref("");
    const contactSheetFilename = ref("");
    const contactSheetFileSize = ref(0);
    const contactSheetFinishedAt = ref(0);
    const contactSheetJobId = ref("");
    const contactSheetPanelVisible = ref(false);
    const showContactSheetPanel = computed(() => contactSheetPanelVisible.value && contactSheetPreviewURL.value !== "");
    const lastTaskRecords = ref({}); // kind -> 上次结果记录；按钮仅当源路径与当前选中视频匹配时显示
    // 批量队列：提交时快照路径+配置，串行执行；运行中可切视频继续提交排队。
    // 条目持久化到 localStorage，刷新后排队继续、运行中按 jobId 恢复。
    const taskQueue = ref(normalizeQueueEntries(pruneQueueEntries(loadTaskQueue())));
    const queueResultCache = {}; // entryId -> 完成时的 job 结果，点条目直接查看
    let queueProcessing = false;
    const showQueuePanel = computed(() => shouldShowQueueList(taskQueue.value));
    const persistQueue = () => saveTaskQueue(taskQueue.value);
    const updateQueueEntry = (id, patch) => {
        taskQueue.value = taskQueue.value.map((entry) => (entry.id === id ? { ...entry, ...patch } : entry));
        persistQueue();
    };
    // 上次结果保留 1 小时；now 每 30 秒刷新，过期按钮实时消失，不等刷新页面。
    const RESULT_TTL_MS = 60 * 60 * 1000;
    const now = ref(Date.now());
    const nowTimer = setInterval(() => {
        now.value = Date.now();
    }, 30 * 1000);
    onUnmounted(() => clearInterval(nowTimer));
    const isResultFresh = (finishedAt) => finishedAt > 0 && now.value - finishedAt < RESULT_TTL_MS;
    const lastTaskHints = computed(() => {
        // 批量时结果统一走队列列表，不再在按钮区重复显示「查看上次」。
        if (shouldShowQueueList(taskQueue.value)) return {};
        const hints = {};
        for (const [kind, record] of Object.entries(lastTaskRecords.value)) {
            if (isResultFresh(record.finishedAt) && sameMediaPath(record.sourcePath, path.value)) {
                hints[kind] = { label: record.label, finishedAt: record.finishedAt };
            }
        }
        if (showRetainedHint.value) {
            hints.screenshot = { label: "截图", finishedAt: resultFinishedAt.value };
        }
        return hints;
    });
    const showRetainedHint = computed(() => hasRetainedResult.value && isResultFresh(resultFinishedAt.value) && sameMediaPath(resultSourcePath.value, path.value));
    const lastTaskResultCache = {}; // {record, job} 点击查看时填回面板
    const sessionCompletedTaskJobIds = new Set(); // 本次会话刚完成的结果已在面板显示，不再弹提示条
    const hasRetainedResult = computed(() => resultItems.value.length > 0 && !resultExpired.value);
    const showResultPanel = computed(() => resultPanelVisible.value && (resultItems.value.length > 0 || resultExpired.value));
    const copyLinksStatus = ref("");
    const copyBBCodeStatus = ref("");
    const noticeText = ref("");
    const noticeType = ref("error");
    let noticeTimer = null;

    const copyOutputLabel = computed(() => copyOutputStatus.value || "复制输出");
    const copyLinksLabel = computed(() => copyLinksStatus.value || "复制链接");
    const copyBBCodeLabel = computed(() => copyBBCodeStatus.value || "复制 BBCode");
    const showOutputPanel = computed(() => activePanel.value === "output" && (busy.value || contactSheetBusy.value || statusMessage.value !== "" || outputText.value !== ""));
    const showImageLinksPanel = computed(() => activePanel.value === "links" && (busy.value || linkStatusText.value !== "" || linkItems.value.length > 0));

    const setBusy = (isBusy, label = "", action = "") => {
        busy.value = isBusy;
        activeAction.value = isBusy ? action : "";
        statusMessage.value = isBusy ? label || "" : "";
        if (!isBusy) {
            stoppingAction.value = "";
        }
    };

    const setOutputText = (text) => {
        outputText.value = typeof text === "string" ? text : "";
    };

    const setLinkStatusText = (text) => {
        linkStatusText.value = typeof text === "string" ? text : "";
    };

    // 当前运行任务的提交时间（队列条目 createdAt）：进度条已用时按它算，
    // 刷新恢复后不从打开页面重新计时。串行队列同一时刻只有一个运行任务。
    let currentTaskSubmittedAt = 0;
    const setTaskProgress = (progress) => {
        const normalized = normalizeTaskProgressPayload(progress);
        if (normalized && currentTaskSubmittedAt > 0) {
            normalized.submittedAt = currentTaskSubmittedAt;
        }
        taskProgress.value = normalized;
    };

    const clearOutputState = () => {
        setOutputText("");
    };

    const clearLinkState = () => {
        linkItems.value = [];
        setLinkStatusText("");
    };

    const clearTaskProgress = () => {
        taskProgress.value = null;
    };

    const anyTaskBusy = () => busy.value || contactSheetBusy.value;

    // 失败/取消/断连都把原因常驻在面板里，只弹 toast 手机上容易错过。
    const showOutputTaskMessage = (message) => {
        activePanel.value = "output";
        setOutputText(message);
    };
    const showLinkTaskMessage = (message) => {
        activePanel.value = "links";
        setLinkStatusText(message);
    };

    const hidePanels = () => {
        activePanel.value = "";
        clearTaskProgress();
    };

    const activateOutputPanel = () => {
        activePanel.value = "output";
        clearTaskProgress();
        clearLinkState();
        clearOutputState();
    };

    const activateImageLinksPanel = (clearLinks = true) => {
        activePanel.value = "links";
        clearTaskProgress();
        clearOutputState();
        if (clearLinks) {
            clearLinkState();
        }
    };

    const showNotice = (message, type = "error") => {
        noticeText.value = typeof message === "string" ? message : "";
        noticeType.value = type === "success" ? "success" : "error";
        if (noticeTimer) {
            clearTimeout(noticeTimer);
        }
        noticeTimer = setTimeout(() => {
            noticeText.value = "";
            noticeType.value = "error";
            noticeTimer = null;
        }, type === "success" ? 2400 : 6000);
    };

    const persistActiveTask = (task) => {
        if (!task || typeof task !== "object") {
            activeTask.value = null;
            clearActiveTask();
            return;
        }
        activeTask.value = task;
        saveActiveTask(task);
    };

    const clearPersistedActiveTask = () => {
        activeTask.value = null;
        clearActiveTask();
    };

    const logConsoleLogs = (label, logs, logEntries = [], isError = false) => {
        const write = isError ? console.error : console.log;
        if (Array.isArray(logEntries) && logEntries.length > 0) {
            for (const entry of logEntries) {
                if (isInternalProgressLog(entry?.message)) {
                    continue;
                }
                write(`[${label}] ${formatStructuredConsoleLogLine(entry)}`);
            }
            return;
        }
        if (typeof logs !== "string" || logs.trim() === "") {
            return;
        }
        const lines = formatConsoleLogLines(logs);
        for (const line of lines) {
            write(`[${label}] ${line}`);
        }
    };

    const logTaskError = (label, err) => {
        if (err?.logEntriesPrinted) {
            return;
        }
        if (err?.canceled) {
            logConsoleLogs(`${label} canceled`, err?.logs, err?.logEntries, false);
            return;
        }
        logConsoleLogs(`${label} failed`, err?.logs, err?.logEntries, true);
    };

    // 轮询网络容错在 utils/async-job：Failed to fetch/5xx 退避重试，
    // 只有 404 过期或 failed/canceled 终态才放弃并清 activeTask。
    const waitForAsyncJob = (fetchJob, jobId, label, onProgress) =>
        pollAsyncJob(fetchJob, jobId, {
            onProgress: (job) => {
                onProgress(job);
            },
            onLogEntries: (entries) => logConsoleLogs(label, "", entries),
            buildTerminalError: (job) =>
                job.status === "failed" || job.status === "canceled"
                    ? buildAsyncJobError(job)
                    : buildAsyncJobError({
                          error: `未知任务状态：${job.status || "unknown"}`,
                          logs: job.logs,
                          logEntries: job.logEntries,
                      }),
        });

    watch(path, (nextValue, previousValue) => {
        if (normalizeTargetPath(nextValue) === normalizeTargetPath(previousValue) || anyTaskBusy()) {
            return;
        }
        clearOutputState();
        clearLinkState();
        hidePanels();
    });

    const applyInfoProgress = (label, action, status, progress = null) => {
        const message = buildInfoProgressMessage(label, status);
        setBusy(true, message, action);
        if (isTerminalTaskStatus(status)) {
            clearTaskProgress();
            return;
        }
        setTaskProgress(resolveTaskProgress(progress, buildInfoFallbackProgress(label, status)));
    };

    const applyDownloadProgress = (status, progress = null) => {
        const message = buildDownloadProgressMessage(status);
        setBusy(true, message, "download-shots");
        if (isTerminalTaskStatus(status)) {
            clearTaskProgress();
            return;
        }
        setTaskProgress(resolveTaskProgress(progress, buildDownloadFallbackProgress(status)));
    };

    const applyLinkProgress = (action, status, progress = null) => {
        const message = buildLinkProgressMessage(action, status);
        setBusy(true, message, action);
        setLinkStatusText(message);
        if (isTerminalTaskStatus(status)) {
            clearTaskProgress();
            return;
        }
        setTaskProgress(resolveTaskProgress(progress, buildLinkFallbackProgress(status)));
    };

    const applyTorrentProgress = (status, progress = null) => {
        const message = buildTorrentProgressMessage(status, progress);
        setBusy(true, message, "make-torrent");
        if (isTerminalTaskStatus(status)) {
            clearTaskProgress();
            return;
        }
        setTaskProgress(resolveTaskProgress(progress, buildTorrentFallbackProgress(status)));
    };

    // 独立合图与下载截图一致：在下方输出面板显示进度条+状态+ETA（TaskProgressBar 共用）。
    const applyContactSheetProgress = (status, progress = null) => {
        activePanel.value = "output";
        setBusy(true, buildContactSheetProgressMessage(status), "contact-sheet");
        if (isTerminalTaskStatus(status)) {
            clearTaskProgress();
            return;
        }
        setTaskProgress(resolveTaskProgress(progress, buildContactSheetFallbackProgress(status)));
    };

    const stopActiveTask = async () => {
        const task = activeTask.value || loadActiveTask();
        if (!task || (busy.value !== true && contactSheetBusy.value !== true)) {
            return;
        }
        if (stoppingAction.value === task.action) {
            return;
        }

        stoppingAction.value = task.action;
        try {
            const job = task.jobType === "info"
                ? await cancelInfoJob(task.jobId)
                : task.jobType === "torrent"
                    ? await cancelTorrentJob(task.jobId)
                    : task.jobType === "contact-sheet"
                        ? await cancelContactSheetJob(task.jobId)
                        : await cancelScreenshotJob(task.jobId);
            // 终态交给轮询循环统一处理（成功结果/下载/取消提示），
            // 这里提前清 activeTask 会把刚成功的结果弄丢。
            applyPersistedTaskProgress(task, job.status, job.progress);
        } catch (err) {
            stoppingAction.value = "";
            showNotice(err?.message || "停止任务失败。");
        }
    };

    const runInfoTask = async ({ label, fields = {}, action, jobId = "", spec = null, onJobCreated = null, submittedAt = 0 }) => {
        const sourcePath = spec?.sourcePath || path.value.trim();
        const baseTask = {
            jobType: "info",
            action,
            panel: "output",
            jobId,
            logLabel: action || label.toLowerCase(),
            sourcePath,
            createdAt: submittedAt > 0 ? submittedAt : Date.now(),
        };
        currentTaskSubmittedAt = baseTask.createdAt;

        try {
            activateOutputPanel();
            applyInfoProgress(label, action, "pending");

            let trackedTask = baseTask;
            if (jobId === "") {
                const job = await createInfoJob(sourcePath, action === "bdinfo" ? "bdinfo" : "mediainfo", fields);
                onJobCreated?.(job.jobId);
                applyInfoProgress(label, action, job.status, job.progress);
                trackedTask = {
                    ...baseTask,
                    jobId: job.jobId,
                };
            }

            persistActiveTask(trackedTask);
            const result = await waitForAsyncJob(fetchInfoJob, trackedTask.jobId, trackedTask.logLabel, (job) => {
                applyInfoProgress(label, action, job.status, job.progress);
            });

            clearPersistedActiveTask();
            sessionCompletedTaskJobIds.add(trackedTask.jobId); saveLastTaskResult({ kind: action === "bdinfo" ? "bdinfo" : "mediainfo", jobId: trackedTask.jobId, label, finishedAt: Date.now(), sourcePath });
            setOutputText(result.output || "没有输出。");
            return { ok: true, jobId: trackedTask.jobId, result };
        } catch (err) {
            if (shouldClearActiveTask(err)) {
                clearPersistedActiveTask();
            }
            logTaskError(baseTask.logLabel, err);

            if (err?.canceled) {
                activateOutputPanel();
                setOutputText(`${label} 任务已取消。`);
                showNotice(`${label} 任务已取消。`);
                return { ok: false, canceled: true, jobId: baseTask.jobId };
            }

            if (!shouldClearActiveTask(err)) {
                showOutputTaskMessage("连接中断，任务仍在服务器运行，回到页面会自动恢复。");
                showNotice("连接中断，任务仍在服务器运行，回到页面会自动恢复。");
                return { ok: false, disconnected: true, jobId: loadActiveTask()?.jobId || jobId };
            }
            showOutputTaskMessage(resolveTaskErrorMessage(err, `${label} 任务已失效，请重新发起。`));
            showNotice(resolveTaskErrorMessage(err, `${label} 任务已失效，请重新发起。`));
            return { ok: false, error: resolveTaskErrorMessage(err, `${label} 任务失败。`), jobId: baseTask.jobId };
        } finally {
            clearTaskProgress();
            setBusy(false);
        }
    };

    const runDownloadTask = async ({ jobId = "", spec = null, onJobCreated = null, suppressAutoDownload = false, submittedAt = 0 } = {}) => {
        const sourcePath = spec?.sourcePath || path.value.trim();
        const baseTask = {
            jobType: "screenshot",
            action: "download-shots",
            panel: "output",
            jobId,
            logLabel: "screenshots download",
            sourcePath,
            createdAt: submittedAt > 0 ? submittedAt : Date.now(),
        };
        currentTaskSubmittedAt = baseTask.createdAt;

        try {
            activateOutputPanel();
            applyDownloadProgress("pending");

            let trackedTask = baseTask;
            if (jobId === "") {
                const job = await createScreenshotJob(sourcePath, spec?.variant ?? screenshotVariant.value, spec?.subtitleMode ?? screenshotSubtitleMode.value, spec?.hdrProcessor ?? screenshotHDRProcessor.value, spec?.sizeMode ?? screenshotSizeMode.value, spec?.count ?? screenshotCount.value, "zip", "", "", [], spec?.contactSheet ?? contactSheet.value, null, spec?.contactSheetCount ?? contactSheetCount?.value ?? 20);
                onJobCreated?.(job.jobId);
                applyDownloadProgress(job.status, job.progress);
                trackedTask = {
                    ...baseTask,
                    jobId: job.jobId,
                };
            }

            persistActiveTask(trackedTask);
            const result = await waitForAsyncJob(fetchScreenshotJob, trackedTask.jobId, trackedTask.logLabel, (job) => {
                applyDownloadProgress(job.status, job.progress);
            });

            if (typeof result.downloadURL !== "string" || result.downloadURL.trim() === "") {
                throw buildAsyncJobError({
                    error: "截图任务已完成，但未返回下载地址。",
                    logs: result.logs,
                    logEntries: result.logEntries,
                });
            }

            clearPersistedActiveTask();
            applyScreenshotResult(trackedTask.jobId, result, { sourcePath });
            // 批量排队时不自动弹下载（浏览器会拦多个），结果在队列列表里点开下载。
            if (!suppressAutoDownload) {
                startPreparedDownload(new URL(result.downloadURL, window.location.origin).toString());
            }
            setOutputText(suppressAutoDownload ? "截图已生成，在任务队列里点开查看。" : jobId === "" ? "截图已生成。" : "截图已生成，正在恢复下载。");
            return { ok: true, jobId: trackedTask.jobId, result };
        } catch (err) {
            if (shouldClearActiveTask(err)) {
                clearPersistedActiveTask();
            }
            logTaskError(baseTask.logLabel, err);

            if (err?.canceled) {
                activateOutputPanel();
                setOutputText("截图任务已取消。");
                showNotice("截图任务已取消。");
                return { ok: false, canceled: true, jobId: baseTask.jobId };
            }

            if (!shouldClearActiveTask(err)) {
                showOutputTaskMessage("连接中断，任务仍在服务器运行，回到页面会自动恢复。");
                showNotice("连接中断，任务仍在服务器运行，回到页面会自动恢复。");
                return { ok: false, disconnected: true, jobId: loadActiveTask()?.jobId || jobId };
            }
            showOutputTaskMessage(resolveTaskErrorMessage(err, "截图任务已失效，请重新发起。"));
            showNotice(resolveTaskErrorMessage(err, "截图任务已失效，请重新发起。"));
            return { ok: false, error: resolveTaskErrorMessage(err, "截图任务失败。"), jobId: baseTask.jobId };
        } finally {
            clearTaskProgress();
            setBusy(false);
        }
    };

    const runLinkTask = async ({ action, jobId = "", variant = "", count = 0, timestamps = [], replaceItemId = "", savedLinkItems = null, spec = null, onJobCreated = null, submittedAt = 0 } = {}) => {
        const previousStatusText = linkStatusText.value;
        const isAppend = action === "append-links";
        const isReplace = action === "rerender-jpg";
        const sourcePath = spec?.sourcePath || path.value.trim();
        const specLinkItems = Array.isArray(spec?.linkItems) ? spec.linkItems : null;
        const baseLinkItems = isAppend || isReplace ? (specLinkItems || (Array.isArray(savedLinkItems) && savedLinkItems.length > 0 ? savedLinkItems : linkItems.value.map((item) => ({ ...item })))) : [];
        const baseTask = {
            jobType: "screenshot",
            action,
            panel: "links",
            jobId,
            logLabel: isReplace ? "screenshots rerender jpg" : "screenshots upload",
            sourcePath,
            createdAt: submittedAt > 0 ? submittedAt : Date.now(),
            linkItems: baseLinkItems,
        };
        currentTaskSubmittedAt = baseTask.createdAt;

        try {
            activateImageLinksPanel(!isAppend && !isReplace);
            applyLinkProgress(action, "pending");

            let trackedTask = baseTask;
            if (jobId === "") {
                const requestedTimestamps = normalizeTimestampList(spec?.timestamps ?? timestamps);
                const customSnapshot = spec?.customImageHost ? { ...spec.customImageHost, key: spec.customImageHost.key || customImageHost?.value?.key || "" } : (customImageHost?.value || {});
                const job = await createScreenshotJob(
                    sourcePath,
                    variant || spec?.variant || screenshotVariant.value,
                    spec?.subtitleMode ?? screenshotSubtitleMode.value,
                    spec?.hdrProcessor ?? screenshotHDRProcessor.value,
                    spec?.sizeMode ?? screenshotSizeMode.value,
                    count > 0 ? count : spec?.count > 0 ? spec.count : requestedTimestamps.length > 0 ? requestedTimestamps.length : screenshotCount.value,
                    "links",
                    spec?.uploadProxyURL ?? uploadProxyURL.value.trim(),
                    spec?.pixhostDomain ?? pixhostDomain.value,
                    requestedTimestamps,
                    spec?.contactSheet ?? contactSheet.value,
                    { provider: spec?.imageHostProvider || imageHostProvider?.value || "pixhost", custom: customSnapshot },
                    spec?.contactSheetCount ?? contactSheetCount?.value ?? 20,
                );
                onJobCreated?.(job.jobId);
                applyLinkProgress(action, job.status, job.progress);
                trackedTask = {
                    ...baseTask,
                    jobId: job.jobId,
                };
            }

            persistActiveTask(trackedTask);
            const result = await waitForAsyncJob(fetchScreenshotJob, trackedTask.jobId, trackedTask.logLabel, (job) => {
                applyLinkProgress(action, job.status, job.progress);
                if (!isReplace) {
                    applyRunningLinkItems(action, baseLinkItems, job);
                }
            });

            clearPersistedActiveTask();
            sessionCompletedTaskJobIds.add(trackedTask.jobId); saveLastTaskResult({ kind: "links", jobId: trackedTask.jobId, label: "图床链接", finishedAt: Date.now(), sourcePath });
            applyLinkResult(action, result.output || "", result, baseLinkItems, spec?.replaceItemId ?? replaceItemId);
            return { ok: true, jobId: trackedTask.jobId, result };
        } catch (err) {
            if (shouldClearActiveTask(err)) {
                clearPersistedActiveTask();
            }
            logTaskError(baseTask.logLabel, err);

            if (err?.canceled) {
                handleCanceledLinkTask(action, previousStatusText);
                showNotice(resolveLinkCanceledNotice(action));
                return { ok: false, canceled: true, jobId: baseTask.jobId };
            }

            if (isAppend || isReplace) {
                const message = resolveTaskErrorMessage(err, isReplace ? "JPG 重拍任务已失效，请重新发起。" : "附加图床任务已失效，请重新发起。");
                showLinkTaskMessage(linkItems.value.length > 0 ? `${message}（已有 ${linkItems.value.length} 条链接保留）` : message);
                showNotice(message);
                return { ok: false, error: message, jobId: baseTask.jobId };
            }

            if (!shouldClearActiveTask(err)) {
                showLinkTaskMessage("连接中断，任务仍在服务器运行，回到页面会自动恢复。");
                showNotice("连接中断，任务仍在服务器运行，回到页面会自动恢复。");
                return { ok: false, disconnected: true, jobId: loadActiveTask()?.jobId || jobId };
            }
            showLinkTaskMessage(resolveTaskErrorMessage(err, "图床任务已失效，请重新发起。"));
            showNotice(resolveTaskErrorMessage(err, "图床任务已失效，请重新发起。"));
            return { ok: false, error: resolveTaskErrorMessage(err, "图床任务失败。"), jobId: baseTask.jobId };
        } finally {
            clearTaskProgress();
            setBusy(false);
        }
    };

    const runTorrentTask = async ({ options = {}, jobId = "", spec = null, onJobCreated = null, suppressAutoDownload = false, submittedAt = 0 } = {}) => {
        const sourcePath = spec?.sourcePath || path.value.trim();
        const baseTask = {
            jobType: "torrent",
            action: "make-torrent",
            panel: "output",
            jobId,
            logLabel: "torrent create",
            sourcePath,
            createdAt: submittedAt > 0 ? submittedAt : Date.now(),
        };
        currentTaskSubmittedAt = baseTask.createdAt;

        try {
            activateOutputPanel();
            applyTorrentProgress("pending");

            let trackedTask = baseTask;
            if (jobId === "") {
                const job = await createTorrentJob(sourcePath, spec?.torrentOptions ?? options);
                onJobCreated?.(job.jobId);
                applyTorrentProgress(job.status, job.progress);
                trackedTask = {
                    ...baseTask,
                    jobId: job.jobId,
                };
            }

            persistActiveTask(trackedTask);
            const result = await waitForAsyncJob(fetchTorrentJob, trackedTask.jobId, trackedTask.logLabel, (job) => {
                applyTorrentProgress(job.status, job.progress);
            });

            if (typeof result.downloadURL !== "string" || result.downloadURL.trim() === "") {
                throw buildAsyncJobError({
                    error: "制种任务已完成，但未返回下载地址。",
                    logs: result.logs,
                    logEntries: result.logEntries,
                });
            }

            clearPersistedActiveTask();
            sessionCompletedTaskJobIds.add(trackedTask.jobId); saveLastTaskResult({ kind: "torrent", jobId: trackedTask.jobId, label: "种子文件", finishedAt: Date.now(), sourcePath });
            if (!suppressAutoDownload) {
                startPreparedDownload(new URL(result.downloadURL, window.location.origin).toString());
            }
            setOutputText(suppressAutoDownload ? "种子已生成，在任务队列里点开下载。" : jobId === "" ? "种子已生成。" : "种子已生成，正在恢复下载。");
            showNotice(suppressAutoDownload ? "种子已生成。" : "种子已开始下载。", "success");
            return { ok: true, jobId: trackedTask.jobId, result };
        } catch (err) {
            if (shouldClearActiveTask(err)) {
                clearPersistedActiveTask();
            }
            logTaskError(baseTask.logLabel, err);

            if (err?.canceled) {
                activateOutputPanel();
                setOutputText("制种任务已取消。");
                showNotice("制种任务已取消。");
                return { ok: false, canceled: true, jobId: baseTask.jobId };
            }

            if (!shouldClearActiveTask(err)) {
                showOutputTaskMessage("连接中断，任务仍在服务器运行，回到页面会自动恢复。");
                showNotice("连接中断，任务仍在服务器运行，回到页面会自动恢复。");
                return { ok: false, disconnected: true, jobId: loadActiveTask()?.jobId || jobId };
            }
            showOutputTaskMessage(resolveTaskErrorMessage(err, "制种任务已失效，请重新发起。"));
            showNotice(resolveTaskErrorMessage(err, "制种任务已失效，请重新发起。"));
            return { ok: false, error: resolveTaskErrorMessage(err, "制种任务失败。"), jobId: baseTask.jobId };
        } finally {
            clearTaskProgress();
            setBusy(false);
        }
    };

    const applyContactSheetResult = (job, finishedAt = Date.now(), sourcePath = path.value.trim()) => {
        contactSheetPreviewURL.value = job.previewURL || job.downloadURL || "";
        contactSheetFullURL.value = job.fullURL || contactSheetPreviewURL.value;
        contactSheetDownloadURL.value = job.downloadURL || job.previewURL || "";
        contactSheetFilename.value = job.filename || "contact-sheet.jpg";
        contactSheetFileSize.value = Number.isFinite(job.fileSize) && job.fileSize > 0 ? job.fileSize : 0;
        contactSheetFinishedAt.value = finishedAt;
        contactSheetJobId.value = job.jobId || "";
        contactSheetPanelVisible.value = contactSheetPreviewURL.value !== "";
        const record = { kind: "contact-sheet", jobId: job.jobId, label: "合图", finishedAt, sourcePath };
        sessionCompletedTaskJobIds.add(job.jobId);
        saveLastTaskResult(record);
        lastTaskResultCache["contact-sheet"] = { record, job };
        lastTaskRecords.value = { ...lastTaskRecords.value, "contact-sheet": record };
    };

    const clearContactSheetPanel = () => {
        const contactEntry = taskQueue.value.find((item) => item.jobId && item.jobId === contactSheetJobId.value);
        if (contactEntry) removeQueueEntry(contactEntry.id);
        contactSheetPanelVisible.value = false;
        contactSheetPreviewURL.value = "";
        contactSheetFullURL.value = "";
        contactSheetDownloadURL.value = "";
        contactSheetFilename.value = "";
        contactSheetFileSize.value = 0;
        contactSheetFinishedAt.value = 0;
        contactSheetJobId.value = "";
        delete lastTaskResultCache["contact-sheet"];
        const records = { ...lastTaskRecords.value };
        delete records["contact-sheet"];
        lastTaskRecords.value = records;
        clearLastTaskResult("contact-sheet");
    };

    // 独立合图与截图共用同一套保留/恢复机制：activeTask 存 localStorage，
    // 刷新/切走回来继续轮询；成功存 lastTaskResult，「查看上次合图」可重开预览。
    const runContactSheetTask = async ({ jobId = "", sourcePath = "", spec = null, onJobCreated = null, submittedAt = 0 } = {}) => {
        const baseTask = {
            jobType: "contact-sheet",
            action: "contact-sheet",
            panel: "contact-sheet",
            jobId,
            logLabel: "contact sheet",
            sourcePath: spec?.sourcePath || sourcePath || path.value.trim(),
            createdAt: submittedAt > 0 ? submittedAt : Date.now(),
        };
        currentTaskSubmittedAt = baseTask.createdAt;
        contactSheetBusy.value = true;
        try {
            activateOutputPanel();
            applyContactSheetProgress("pending");
            let trackedTask = baseTask;
            if (jobId === "") {
                const job = await createContactSheetJob(baseTask.sourcePath, spec?.subtitleMode ?? screenshotSubtitleMode.value, spec?.hdrProcessor ?? screenshotHDRProcessor.value, spec?.sizeMode ?? screenshotSizeMode.value, spec?.contactSheetCount ?? contactSheetCount?.value ?? 20);
                onJobCreated?.(job.jobId);
                applyContactSheetProgress(job.status, job.progress);
                trackedTask = { ...baseTask, jobId: job.jobId };
            }
            persistActiveTask(trackedTask);
            const result = await waitForAsyncJob(fetchContactSheetJob, trackedTask.jobId, trackedTask.logLabel, (job) => {
                applyContactSheetProgress(job.status, job.progress);
            });
            clearPersistedActiveTask();
            if (!result.previewURL && !result.downloadURL) {
                throw buildAsyncJobError({ error: "合图任务已完成，但未返回图片地址。" });
            }
            applyContactSheetResult(result, Date.now(), trackedTask.sourcePath);
            setOutputText("合图已生成。");
            showNotice("合图已生成。", "success");
            return { ok: true, jobId: trackedTask.jobId, result };
        } catch (err) {
            if (shouldClearActiveTask(err)) {
                clearPersistedActiveTask();
            }
            logTaskError(baseTask.logLabel, err);
            if (err?.canceled) {
                showOutputTaskMessage("合图任务已取消。");
                showNotice("合图任务已取消。");
                return { ok: false, canceled: true, jobId: baseTask.jobId };
            }
            if (!shouldClearActiveTask(err)) {
                showOutputTaskMessage("连接中断，合图仍在服务器运行，回到页面会自动恢复。");
                showNotice("连接中断，合图仍在服务器运行，回到页面会自动恢复。");
                return { ok: false, disconnected: true, jobId: loadActiveTask()?.jobId || jobId };
            }
            showOutputTaskMessage(resolveTaskErrorMessage(err, "合图任务已失效，请重新生成。"));
            showNotice(resolveTaskErrorMessage(err, "合图任务已失效，请重新生成。"));
            return { ok: false, error: resolveTaskErrorMessage(err, "合图任务失败。"), jobId: baseTask.jobId };
        } finally {
            contactSheetBusy.value = false;
            clearTaskProgress();
            setBusy(false);
        }
    };


    // ---- 批量队列引擎 ----
    // 提交时快照路径与全部配置，之后切视频/改配置不影响已排队任务。
    // 串行执行（后端同时也只跑 1 个），结果条目保留 1 小时，点条目查看各自结果。
    // 内存里只存条目元数据与 job 结果（链接/文件名），图片文件在服务器磁盘上。
    const MAX_QUEUE_ENTRIES = 20;
    const buildSpec = (extra = {}) => ({
        sourcePath: path.value.trim(),
        variant: screenshotVariant.value,
        subtitleMode: screenshotSubtitleMode.value,
        hdrProcessor: screenshotHDRProcessor.value,
        sizeMode: screenshotSizeMode.value,
        count: screenshotCount.value,
        contactSheet: contactSheet.value,
        contactSheetCount: contactSheetCount?.value ?? 20,
        pixhostDomain: pixhostDomain.value,
        uploadProxyURL: uploadProxyURL.value.trim(),
        imageHostProvider: imageHostProvider?.value || "pixhost",
        customImageHost: { ...(customImageHost?.value || {}) },
        ...extra,
    });

    const submitQueueTask = (action, specExtra = {}) => {
        const spec = buildSpec(specExtra);
        if (!spec.sourcePath) {
            showNotice("请先选择媒体路径。");
            return null;
        }
        const duplicate = findDuplicateQueueEntry(taskQueue.value, action, spec.sourcePath);
        if (duplicate) {
            showNotice(`这个视频的${duplicate.label}已在队列中，不用重复提交。`);
            return duplicate;
        }
        taskQueue.value = pruneQueueEntries(taskQueue.value);
        if (taskQueue.value.length >= MAX_QUEUE_ENTRIES) {
            showNotice(`队列已满（${MAX_QUEUE_ENTRIES} 条），先清除已完成的再提交。`);
            return null;
        }
        const entry = createQueueEntry({ action, sourcePath: spec.sourcePath, spec });
        const ahead = taskQueue.value.filter(isQueueEntryActive).length;
        taskQueue.value = [...taskQueue.value, entry];
        persistQueue();
        if (ahead > 0) {
            showNotice(`已加入队列，前面还有 ${ahead} 个任务。`, "success");
        }
        void processQueue();
        return entry;
    };

    const dispatchQueueEntry = async (entry) => {
        const spec = entry.spec || {};
        const onJobCreated = (jobId) => updateQueueEntry(entry.id, { jobId });
        const suppressAutoDownload = taskQueue.value.length > 1;
        switch (entry.action) {
            case "mediainfo":
                return runInfoTask({ label: "MediaInfo", action: "mediainfo", jobId: entry.jobId, spec, onJobCreated, submittedAt: entry.createdAt });
            case "bdinfo":
                return runInfoTask({ label: "BDInfo", action: "bdinfo", fields: spec.fields || {}, jobId: entry.jobId, spec, onJobCreated, submittedAt: entry.createdAt });
            case "download-shots":
                return runDownloadTask({ jobId: entry.jobId, spec, onJobCreated, suppressAutoDownload, submittedAt: entry.createdAt });
            case "output-links":
            case "append-links":
            case "rerender-jpg":
                return runLinkTask({ action: entry.action, jobId: entry.jobId, spec, onJobCreated, submittedAt: entry.createdAt });
            case "make-torrent":
                return runTorrentTask({ jobId: entry.jobId, spec, onJobCreated, suppressAutoDownload, submittedAt: entry.createdAt });
            case "contact-sheet":
                return runContactSheetTask({ jobId: entry.jobId, spec, onJobCreated, submittedAt: entry.createdAt });
            default:
                return { ok: false, error: `未知任务：${entry.action}` };
        }
    };

    const processQueue = async () => {
        if (queueProcessing) return;
        queueProcessing = true;
        try {
            // 刷新恢复：只保留最早一条 running，其余退回排队（保留 jobId）。
            taskQueue.value = normalizeQueueEntries(taskQueue.value);
            persistQueue();
            for (;;) {
                // 严格按提交顺序：运行中（刷新恢复带 jobId）先续轮询，
                // 排队任务不能抢先提交，否则进度显示等待中的新任务 0%。
                const entry = pickNextQueueEntry(taskQueue.value);
                if (!entry) break;
                updateQueueEntry(entry.id, { status: "running", error: "" });
                const outcome = await dispatchQueueEntry({ ...entry, status: "running" });
                if (outcome?.disconnected) {
                    // 连接中断：条目保持 running，回到页面/联网后 processQueue 续上。
                    if (outcome.jobId) updateQueueEntry(entry.id, { jobId: outcome.jobId });
                    break;
                }
                if (outcome?.ok) {
                    // 只缓存结果元数据（链接/文件名），日志文本不进内存缓存。
                    queueResultCache[entry.id] = outcome.result ? { ...outcome.result, logs: "", logEntries: [] } : null;
                    updateQueueEntry(entry.id, {
                        status: "succeeded",
                        jobId: outcome.jobId || entry.jobId,
                        finishedAt: Date.now(),
                        error: "",
                    });
                } else if (outcome?.canceled) {
                    updateQueueEntry(entry.id, { status: "canceled", finishedAt: Date.now(), error: "" });
                } else {
                    updateQueueEntry(entry.id, {
                        status: "failed",
                        finishedAt: Date.now(),
                        error: outcome?.error || "任务失败。",
                    });
                }
            }
        } finally {
            queueProcessing = false;
        }
    };

    const cancelQueuedEntry = (id) => {
        const entry = taskQueue.value.find((item) => item.id === id);
        if (!entry || entry.status !== "queued") return;
        updateQueueEntry(id, { status: "canceled", finishedAt: Date.now() });
    };

    const removeQueueEntry = (id) => {
        delete queueResultCache[id];
        taskQueue.value = taskQueue.value.filter((item) => item.id !== id);
        persistQueue();
    };

    const clearFinishedQueueEntries = () => {
        for (const entry of taskQueue.value) {
            if (isQueueEntryFinished(entry)) delete queueResultCache[entry.id];
        }
        taskQueue.value = taskQueue.value.filter((item) => !isQueueEntryFinished(item));
        persistQueue();
    };

    // 点队列条目查看它自己的结果：优先内存缓存（只有链接/文件名等元数据），
    // 刷新后凭 jobId 从服务器取回（图片文件在服务器磁盘保留 1 小时）。
    const viewQueueEntry = async (id) => {
        const entry = taskQueue.value.find((item) => item.id === id);
        if (!entry || entry.status !== "succeeded") return;
        let job = queueResultCache[id];
        if (!job) {
            if (!entry.jobId) return;
            const fetchJob = entry.action === "mediainfo" || entry.action === "bdinfo"
                ? fetchInfoJob
                : entry.action === "make-torrent"
                    ? fetchTorrentJob
                    : entry.action === "contact-sheet"
                        ? fetchContactSheetJob
                        : fetchScreenshotJob;
            try {
                job = await fetchJobWithRetry(fetchJob, entry.jobId, { retryWindowMs: 30 * 1000 });
            } catch (err) {
                showNotice(err?.status === 404 ? "这条结果已过期（保留 1 小时）。" : "取回结果失败，稍后再试。");
                if (err?.status === 404) removeQueueEntry(id);
                return;
            }
            if (job.status !== "succeeded") {
                showNotice("这条结果已不可用。");
                return;
            }
            queueResultCache[id] = job;
        }
        switch (entry.action) {
            case "mediainfo":
            case "bdinfo":
                activateOutputPanel();
                setOutputText(job.output || "没有输出。");
                break;
            case "download-shots":
                applyScreenshotResult(entry.jobId, job, { sourcePath: entry.sourcePath, finishedAt: entry.finishedAt });
                break;
            case "output-links":
            case "append-links":
            case "rerender-jpg":
                activateImageLinksPanel(true);
                applyLinkResult(entry.action, job.output || "", job, entry.spec?.linkItems || [], entry.spec?.replaceItemId || "");
                break;
            case "contact-sheet":
                applyContactSheetResult(job, entry.finishedAt, entry.sourcePath);
                break;
            case "make-torrent":
                if (typeof job.downloadURL === "string" && job.downloadURL.trim() !== "") {
                    startPreparedDownload(new URL(job.downloadURL, window.location.origin).toString());
                    showNotice("种子已开始下载。", "success");
                }
                break;
            default:
        }
    };

    const downloadContactSheet = async () => {
        if (!hasInput.value) {
            showNotice("请先选择媒体路径。");
            return;
        }
        submitQueueTask("contact-sheet");
    };

    const runInfo = async (url, label, fields = {}, action = "") => {
        if (!hasInput.value) {
            showNotice("请先选择媒体路径。");
            return;
        }
        void url;
        void label;
        submitQueueTask(action === "bdinfo" ? "bdinfo" : "mediainfo", { fields });
    };

    // 路径宽容匹配：规范化后相等，或「记录=文件、当前=其所在文件夹」单向父目录匹配，
    // 或文件夹名与文件主名一致（如 SSIS-985/SSIS-985.mp4）。
    // 反向（记录=文件夹、当前=文件夹内任意文件）不匹配，避免同文件夹不同文件误判。
    // 约定参数顺序：a=记录路径，b=当前选中路径。
    const normalizeMediaPath = (value) =>
        String(value || "")
            .trim()
            .replace(/\\/g, "/")
            .replace(/\/{2,}/g, "/")
            .replace(/\/+$/, "");
    const sameMediaPath = (a, b) => {
        const left = normalizeMediaPath(a);
        const right = normalizeMediaPath(b);
        if (left === "" || right === "") return false;
        if (left === right) return true;
        const base = (p) => p.split("/").filter(Boolean).pop() || "";
        const parent = (p) => p.split("/").slice(0, -1).join("/");
        // 只认直接父目录关系：一方是另一方的直接父文件夹
        if (parent(left) === right) {
            // 记录=文件、当前=其文件夹：正常情况（上次选文件、这次选文件夹）
            return true;
        }
        if (parent(right) === left) {
            // 记录=文件夹、当前=文件夹内文件：仅文件夹名与文件主名一致才算同一媒体，
            // 如记录 SSIS-985、当前 SSIS-985/SSIS-985.mp4；同文件夹其他文件不匹配。
            const folderName = base(left);
            const fileStem = base(right).replace(/\.[^.]+$/, "");
            return folderName !== "" && folderName === fileStem;
        }
        return false;
    };

    const downloadShots = async () => {
        if (!hasInput.value) {
            showNotice("请先选择媒体路径。");
            return;
        }
        // 队列运行中直接排队，不弹「之前的截图还在」打断批量提交。
        if (!anyTaskBusy() && hasRetainedResult.value && sameMediaPath(resultSourcePath.value, path.value)) {
            if (Date.now() - resultFinishedAt.value < RESULT_TTL_MS) {
                downloadChoiceOpen.value = true;
                return;
            }
            // 已过 1 小时保留期：不弹「之前的截图还在」，直接重新截图。
            resultExpired.value = true;
            resultPanelVisible.value = false;
        }
        submitQueueTask("download-shots");
    };

    const viewRetainedResult = () => {
        downloadChoiceOpen.value = false;
        resultPanelVisible.value = true;
    };

    const reshootRetainedResult = async () => {
        downloadChoiceOpen.value = false;
        resultPanelVisible.value = false;
        submitQueueTask("download-shots");
    };

    const cancelDownloadChoice = () => {
        downloadChoiceOpen.value = false;
    };

    const outputShotLinks = async () => {
        if (!hasInput.value) {
            showNotice("请先选择媒体路径。");
            return;
        }
        submitQueueTask("output-links");
    };

    const makeTorrent = async (options = {}) => {
        if (!hasInput.value) {
            showNotice("请先选择媒体路径。");
            return false;
        }
        return submitQueueTask("make-torrent", { torrentOptions: { ...options } }) !== null;
    };

    const appendShotLinks = async () => {
        if (!hasInput.value) {
            showNotice("请先选择媒体路径。");
            return;
        }
        submitQueueTask("append-links", { linkItems: linkItems.value.map((item) => ({ ...item })) });
    };

    const rerenderLossyLinkAsJPG = async (item) => {
        if (!hasInput.value) {
            showNotice("请先选择媒体路径。");
            return;
        }
        if (!item?.isLossy) {
            showNotice("只有有损压缩的 PNG 才需要重拍 JPG。");
            return;
        }

        const timestamp = screenshotTimestampFromLinkItem(item);
        if (timestamp === "") {
            showNotice("无法从文件名识别截图时间点。");
            return;
        }
        submitQueueTask("rerender-jpg", {
            variant: "jpg",
            count: 1,
            timestamps: [timestamp],
            replaceItemId: item.id,
            linkItems: linkItems.value.map((entry) => ({ ...entry })),
        });
    };

    const downloadLosslessOriginal = async (item) => {
        if (downloadingOriginalIds.value.includes(item?.id)) {
            return;
        }
        if (!item?.isLossy || !item.originalDownloadURL) {
            showNotice("当前截图未保留无损原图，请重新生成截图。");
            return;
        }
        downloadingOriginalIds.value.push(item.id);
        try {
            await downloadOriginalPNG(item.originalDownloadURL, item.filename);
            showNotice("无损原图已开始下载。", "success");
        } catch (err) {
            showNotice(err?.message || "无损原图下载失败。");
        } finally {
            downloadingOriginalIds.value = downloadingOriginalIds.value.filter((id) => id !== item.id);
        }
    };

    const applyScreenshotResult = (jobId, result, { sourcePath = "", finishedAt = 0 } = {}) => {
        const items = Array.isArray(result?.resultFiles) ? result.resultFiles : [];
        if (items.length === 0) {
            return;
        }
        resultItems.value = items;
        resultZipURL.value = result.resultZipURL || "";
        resultJobId.value = jobId;
        resultSourcePath.value = result.resultSourcePath || sourcePath || path.value.trim();
        resultFinishedAt.value = finishedAt || Date.now();
        resultExpired.value = false;
        resultPanelVisible.value = true;
        saveLastZipResult(jobId, resultFinishedAt.value, resultSourcePath.value);
    };

    const clearScreenshotResultPanel = () => {
        if (resultJobId.value !== "") {
            void clearScreenshotResult(resultJobId.value);
            const entry = taskQueue.value.find((item) => item.jobId === resultJobId.value);
            if (entry) removeQueueEntry(entry.id);
        }
        resultItems.value = [];
        resultZipURL.value = "";
        resultJobId.value = "";
        resultSourcePath.value = "";
        resultFinishedAt.value = 0;
        resultExpired.value = false;
        resultPanelVisible.value = false;
        clearLastZipResult();
    };

    const restoreLastScreenshotResult = async () => {
        if (resultItems.value.length > 0) {
            return;
        }
        const saved = loadLastZipResult();
        if (!saved) {
            return;
        }
        try {
            const job = await fetchJobWithRetry(fetchScreenshotJob, saved.jobId, { retryWindowMs: 2 * 60 * 1000 });
            if (Array.isArray(job.resultFiles) && job.resultFiles.length > 0) {
                resultItems.value = job.resultFiles;
                resultZipURL.value = job.resultZipURL || "";
                resultJobId.value = saved.jobId;
                resultSourcePath.value = job.resultSourcePath || saved.sourcePath || "";
                resultFinishedAt.value = saved.finishedAt;
                resultExpired.value = false;
                resultPanelVisible.value = false;
                return;
            }
            if (job.status === "succeeded") {
                // 任务还在但结果文件已清掉/过期：真过期。
                const expired = new Error("result expired");
                expired.status = 404;
                throw expired;
            }
            // 任务未成功结束（如仍在跑）：保留记录，待下次恢复时重试。
            resultSourcePath.value = saved.sourcePath || "";
            resultJobId.value = saved.jobId;
            resultFinishedAt.value = saved.finishedAt;
        } catch (err) {
            if (err?.status === 404) {
                // 真过期：清掉本地记录，面板显示已过期。
                clearLastZipResult();
                resultItems.value = [];
                resultZipURL.value = "";
                resultJobId.value = saved.jobId;
                resultSourcePath.value = saved.sourcePath || "";
                resultFinishedAt.value = saved.finishedAt;
                resultExpired.value = true;
                resultPanelVisible.value = false;
                return;
            }
            // 网络错误等临时失败：保留本地记录与 sourcePath，不误判过期，
            // 切回页面（visibilitychange）或刷新时会再次尝试恢复。
            resultJobId.value = saved.jobId;
            resultSourcePath.value = saved.sourcePath || "";
            resultFinishedAt.value = saved.finishedAt;
            resultExpired.value = false;
            resultPanelVisible.value = false;
        }
    };

    const restoreLastTaskResult = async () => {
        const saved = loadLastTaskResults();
        for (const [kind, record] of Object.entries(saved)) {
            if (lastTaskRecords.value[kind] || sessionCompletedTaskJobIds.has(record.jobId)) {
                continue;
            }
            if (Date.now() - record.finishedAt > 60 * 60 * 1000) {
                clearLastTaskResult(kind);
                continue;
            }
            try {
                // 恢复读取同样退避重试网络错误；只有 404 才清记录（见 catch）。
                const fetchJob = kind === "mediainfo" || kind === "bdinfo"
                    ? fetchInfoJob
                    : kind === "torrent"
                        ? fetchTorrentJob
                        : kind === "contact-sheet"
                            ? fetchContactSheetJob
                            : fetchScreenshotJob;
                const job = await fetchJobWithRetry(fetchJob, record.jobId, { retryWindowMs: 2 * 60 * 1000 });
                if (job.status !== "succeeded") {
                    continue;
                }
                lastTaskResultCache[kind] = { record, job };
                lastTaskRecords.value = { ...lastTaskRecords.value, [kind]: record };
            } catch (err) {
                if (err?.status === 404) {
                    clearLastTaskResult(kind);
                }
            }
        }
    };

    const viewLastTaskResult = (kind) => {
        if (kind === "screenshot") {
            viewRetainedResult();
            return;
        }
        const cached = lastTaskResultCache[kind];
        if (!cached) {
            return;
        }
        const { job } = cached;
        if (kind === "mediainfo" || kind === "bdinfo") {
            activateOutputPanel();
            setOutputText(job.output || "没有输出。");
        } else if (kind === "links") {
            activateImageLinksPanel(true);
            applyLinkResult("output-links", job.output || "", job, [], "");
        } else if (kind === "contact-sheet") {
            applyContactSheetResult(job, cached.record.finishedAt, cached.record.sourcePath);
        } else if (kind === "torrent" && typeof job.downloadURL === "string" && job.downloadURL.trim() !== "") {
            activateOutputPanel();
            startPreparedDownload(new URL(job.downloadURL, window.location.origin).toString());
            setOutputText("种子已生成，正在下载。");
        }
    };

    let resumingPersistedTask = false;
    const resumePersistedTask = async () => {
        if (resumingPersistedTask || busy.value || contactSheetBusy.value) {
            return;
        }
        const persistedTask = loadActiveTask();
        if (!persistedTask) {
            return;
        }
        resumingPersistedTask = true;
        try {
            await resumePersistedTaskInner(persistedTask);
        } finally {
            resumingPersistedTask = false;
        }
    };

    const resumePersistedTaskInner = async (persistedTask) => {

        switch (persistedTask.action) {
            case "mediainfo":
                await runInfoTask({ label: "MediaInfo", action: "mediainfo", jobId: persistedTask.jobId, submittedAt: persistedTask.createdAt });
                return;
            case "bdinfo":
                await runInfoTask({ label: "BDInfo", action: "bdinfo", fields: {}, jobId: persistedTask.jobId, submittedAt: persistedTask.createdAt });
                return;
            case "download-shots":
                await runDownloadTask({ jobId: persistedTask.jobId, submittedAt: persistedTask.createdAt });
                return;
            case "output-links":
                await runLinkTask({ action: "output-links", jobId: persistedTask.jobId, submittedAt: persistedTask.createdAt });
                return;
            case "append-links":
                await runLinkTask({ action: "append-links", jobId: persistedTask.jobId, savedLinkItems: persistedTask.linkItems, submittedAt: persistedTask.createdAt });
                return;
            case "rerender-jpg":
                await runLinkTask({ action: "rerender-jpg", jobId: persistedTask.jobId, savedLinkItems: persistedTask.linkItems, submittedAt: persistedTask.createdAt });
                return;
            case "make-torrent":
                await runTorrentTask({ jobId: persistedTask.jobId, submittedAt: persistedTask.createdAt });
                return;
            case "contact-sheet":
                await runContactSheetTask({ jobId: persistedTask.jobId, sourcePath: persistedTask.sourcePath, submittedAt: persistedTask.createdAt });
                return;
            default:
                clearPersistedActiveTask();
        }
    };

    const clearOutputText = () => {
        clearOutputState();
        if (activePanel.value === "output") {
            hidePanels();
        }
    };

    const clearLinkItems = () => {
        clearLinkState();
        if (activePanel.value === "links") {
            hidePanels();
        }
    };

    const copyOutputText = async () => {
        const text = buildCopyText(outputText.value, []);
        if (text.trim() === "") {
            showNotice("没有可复制的内容。");
            return;
        }

        try {
            await copyText(text);
            copyOutputStatus.value = "已复制";
            setTimeout(() => {
                copyOutputStatus.value = "";
            }, 1200);
        } catch (err) {
            showNotice(err?.message || "复制失败。");
        }
    };

    const downloadOutputText = () => {
        const text = outputText.value;
        if (text.trim() === "") {
            showNotice("没有可下载的内容。");
            return;
        }
        const base = (path.value || "").trim().split("/").filter(Boolean).pop() || "minfo";
        const name = base.replace(/\.[^.]+$/, "") + ".nfo";
        const blob = new Blob([text], { type: "application/octet-stream" });
        const url = URL.createObjectURL(blob);
        const a = document.createElement("a");
        a.href = url;
        a.download = name;
        document.body.appendChild(a);
        a.click();
        a.remove();
        URL.revokeObjectURL(url);
    };

    const copyLinks = async () => {
        const text = buildLinkText(linkItems.value);
        if (text.trim() === "") {
            showNotice("没有可复制的链接。");
            return;
        }

        try {
            await copyText(text);
            copyLinksStatus.value = "已复制";
            setTimeout(() => {
                copyLinksStatus.value = "";
            }, 1200);
        } catch (err) {
            showNotice(err?.message || "复制链接失败。");
        }
    };

    const copyBBCode = async () => {
        const text = buildBBCodeText(linkItems.value);
        if (text.trim() === "") {
            showNotice("没有可复制的 BBCode。");
            return;
        }

        try {
            await copyText(text);
            copyBBCodeStatus.value = "已复制";
            setTimeout(() => {
                copyBBCodeStatus.value = "";
            }, 1200);
        } catch (err) {
            showNotice(err?.message || "复制 BBCode 失败。");
        }
    };

    const copyLinkItem = async (url) => {
        const text = typeof url === "string" ? url.trim() : "";
        if (text === "") {
            showNotice("没有可复制的链接。");
            return;
        }

        try {
            await copyText(text);
            showNotice("已复制。", "success");
        } catch (err) {
            showNotice(err?.message || "复制链接失败。");
        }
    };

    const removeLink = (id) => {
        // 图床任务运行中进度会刷新链接列表，此时删会冲突；其它任务运行中可删。
        if (busy.value && ["output-links", "append-links", "rerender-jpg"].includes(activeAction.value)) {
            return;
        }

        const nextItems = linkItems.value.filter((item) => item.id !== id);
        if (nextItems.length === linkItems.value.length) {
            return;
        }

        linkItems.value = nextItems;
        if (nextItems.length === 0) {
            clearLinkState();
            if (activePanel.value === "links") {
                hidePanels();
            }
            return;
        }
        setLinkStatusText(`已移除 1 条图床链接，当前共 ${nextItems.length} 条。`);
    };

    const recoverPersistedState = () => {
        void (async () => {
            if (taskQueue.value.some(isQueueEntryActive)) {
                // 队列接管恢复：运行中续轮询、排队中继续执行，不再走单任务恢复避免重复。
                await processQueue();
            } else {
                await resumePersistedTask();
            }
            await restoreLastScreenshotResult();
            await restoreLastTaskResult();
        })();
    };
    recoverPersistedState();
    if (typeof document !== "undefined") {
        document.addEventListener("visibilitychange", () => {
            if (document.visibilityState !== "visible") {
                return;
            }
            // 熄屏/切后台回来：有进行中任务则恢复轮询并显示结果；
            // 轮询还在跑时 busy 为 true，resume 内部会跳过，不重复。
            recoverPersistedState();
        });
    }
    if (typeof window !== "undefined") {
        // 移动网络断开又恢复时主动续上：activeTask 未被网络错误清除，
        // 这里重新轮询/恢复结果，不必等用户刷新页面。
        window.addEventListener("online", recoverPersistedState);
        window.addEventListener("pageshow", recoverPersistedState);
    }

    return {
        outputText,
        linkItems,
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
        rerenderLossyLinkAsJPG,
        downloadLosslessOriginal,
        downloadingOriginalIds,
        stopActiveTask,
        clearOutputText,
        clearLinkItems,
        copyOutputText,
        downloadOutputText,
        copyLinks,
        copyBBCode,
        copyLinkItem,
        removeLink,
    };

    function applyPersistedTaskProgress(task, status, progress) {
        switch (task.action) {
            case "mediainfo":
                applyInfoProgress("MediaInfo", "mediainfo", status, progress);
                return;
            case "bdinfo":
                applyInfoProgress("BDInfo", "bdinfo", status, progress);
                return;
            case "download-shots":
                applyDownloadProgress(status, progress);
                return;
            case "output-links":
            case "append-links":
            case "rerender-jpg":
                applyLinkProgress(task.action, status, progress);
                return;
            case "make-torrent":
                applyTorrentProgress(status, progress);
                return;
            case "contact-sheet":
                applyContactSheetProgress(status, progress);
                return;
            default:
        }
    }


    function applyRunningLinkItems(action, baseItems, result = {}) {
        if (isTerminalTaskStatus(result?.status)) {
            return;
        }

        const decoratedLinks = buildDecoratedLinkItems(result, result?.output || "");
        if (decoratedLinks.length === 0) {
            return;
        }

        const { items } = mergeOutputLinks(action === "append-links" ? baseItems : [], decoratedLinks);
        linkItems.value = items;
    }

    function applyLinkResult(action, output, result = {}, baseItems = [], replaceItemId = "") {
        const decoratedLinks = buildDecoratedLinkItems(result, output);
        if (action === "rerender-jpg") {
            if (decoratedLinks.length > 0) {
                replaceLossyLinkWithJPG(baseItems, decoratedLinks[0], replaceItemId);
                return;
            }
            setLinkStatusText(output || "没有返回 JPG 图床链接。");
            return;
        }

        if (action === "append-links") {
            if (decoratedLinks.length > 0) {
                const { items, addedCount, duplicateCount } = mergeOutputLinks(baseItems, decoratedLinks);
                linkItems.value = items;

                if (addedCount === 0) {
                    setLinkStatusText(`本次没有新增图床链接，当前共 ${linkItems.value.length} 条。`);
                } else if (duplicateCount > 0) {
                    setLinkStatusText(`新增 ${addedCount} 条图床链接，忽略 ${duplicateCount} 条重复链接，当前共 ${linkItems.value.length} 条。`);
                } else {
                    setLinkStatusText(`新增 ${addedCount} 条图床链接，当前共 ${linkItems.value.length} 条。`);
                }
                return;
            }

            setLinkStatusText(output || "没有返回图床链接。");
            return;
        }

        if (decoratedLinks.length > 0) {
            const { items, addedCount, duplicateCount } = mergeOutputLinks([], decoratedLinks);
            linkItems.value = items;

            if (addedCount === 0) {
                setLinkStatusText("本次没有生成可用图床链接。");
            } else if (duplicateCount > 0) {
                setLinkStatusText(`已生成 ${addedCount} 条图床链接，忽略 ${duplicateCount} 条重复链接。`);
            } else {
                setLinkStatusText(`已生成 ${addedCount} 条图床链接。`);
            }
            return;
        }

        setLinkStatusText(output || "没有返回图床链接。");
    }

    function handleCanceledLinkTask(action, previousStatusText) {
        if (action === "append-links") {
            if (linkItems.value.length > 0) {
                setLinkStatusText(`已取消追加图床任务，当前共 ${linkItems.value.length} 条。`);
                return;
            }
            activateImageLinksPanel(false);
            setLinkStatusText("已取消追加图床任务。");
            return;
        }
        if (action === "rerender-jpg") {
            if (linkItems.value.length > 0) {
                setLinkStatusText(previousStatusText || `已取消 JPG 重拍任务，当前共 ${linkItems.value.length} 条。`);
                return;
            }
            activateImageLinksPanel(false);
            setLinkStatusText("已取消 JPG 重拍任务。");
            return;
        }

        activateImageLinksPanel(true);
        setLinkStatusText("已取消图床任务。");
    }

    function replaceLossyLinkWithJPG(baseItems, incomingLink, replaceItemId) {
        const { items: normalizedItems } = mergeOutputLinks([], [incomingLink]);
        const replacement = normalizedItems[0];
        if (!replacement) {
            setLinkStatusText("JPG 重拍完成，但没有可用图床链接。");
            return;
        }

        const oldIndex = baseItems.findIndex((item) => item.id === replaceItemId);
        if (oldIndex < 0) {
            const { items, addedCount } = mergeOutputLinks(baseItems, [incomingLink]);
            linkItems.value = items;
            setLinkStatusText(addedCount > 0 ? `已重拍 JPG 并新增 1 条图床链接，当前共 ${items.length} 条。` : `JPG 图床链接已存在，当前共 ${items.length} 条。`);
            return;
        }

        const duplicateIndex = baseItems.findIndex((item, index) => index !== oldIndex && item.url === replacement.url);
        if (duplicateIndex >= 0) {
            const nextItems = baseItems.filter((_, index) => index !== oldIndex);
            linkItems.value = nextItems;
            setLinkStatusText(`JPG 图床链接已存在，已移除原有损 PNG，当前共 ${nextItems.length} 条。`);
            return;
        }

        const nextItems = baseItems.map((item, index) => (index === oldIndex ? replacement : item));
        linkItems.value = nextItems;
        setLinkStatusText("已重拍 JPG 并替换原有损 PNG。");
    }
}

function buildDecoratedLinkItems(result = {}, output = "") {
    const metadataItems = Array.isArray(result?.linkItems) ? result.linkItems : [];
    if (metadataItems.length > 0) {
        return decorateLossyLinkItems(metadataItems, result?.pngLossyIndexes, result?.pngLossyFiles);
    }

    const links = extractDirectLinks(output);
    return decorateLossyLinkItems(links, result?.pngLossyIndexes, result?.pngLossyFiles);
}

function decorateLossyLinkItems(links, lossyIndexes = [], lossyFiles = []) {
    const indexSet = new Set(
        Array.isArray(lossyIndexes)
            ? lossyIndexes
                .map((item) => Number.parseInt(`${item}`, 10))
                .filter((item) => Number.isFinite(item) && item >= 0)
            : [],
    );
    const files = Array.isArray(lossyFiles)
        ? lossyFiles.filter((item) => typeof item === "string" && item.trim() !== "")
        : [];
    const lossyNames = files.map((item) => item.trim().toLowerCase()).filter((item) => item !== "");

    return links.map((item, index) => {
        const normalized = normalizeDecoratedLinkInput(item);
        const filename = normalized.filename || extractFilenameFromURL(normalized.url);
        const isLossy = indexSet.has(index) || isLossyFilename(filename, lossyNames);
        return {
            url: normalized.url,
            thumbnailURL: normalized.thumbnailURL,
            originalDownloadURL: normalized.originalDownloadURL,
            filename,
            size: normalized.size,
            width: normalized.width,
            height: normalized.height,
            isLossy,
            lossyTooltip: isLossy ? "为满足图床要求该图片已被有损压缩" : "",
        };
    });
}

function normalizeDecoratedLinkInput(value) {
    if (typeof value === "string") {
        return {
            url: value,
            thumbnailURL: "",
            filename: "",
            size: 0,
            width: 0,
            height: 0,
        };
    }

    if (!value || typeof value !== "object") {
        return {
            url: "",
            thumbnailURL: "",
            filename: "",
            size: 0,
            width: 0,
            height: 0,
        };
    }

    return {
        url: typeof value.url === "string" ? value.url : "",
        thumbnailURL: typeof value.thumbnailURL === "string" ? value.thumbnailURL : "",
        originalDownloadURL: typeof value.originalDownloadURL === "string" ? value.originalDownloadURL : "",
        filename: typeof value.filename === "string" ? value.filename.trim() : "",
        size: normalizePositiveInteger(value.size),
        width: normalizePositiveInteger(value.width),
        height: normalizePositiveInteger(value.height),
    };
}

function normalizeTimestampList(values) {
    if (!Array.isArray(values)) {
        return [];
    }
    return values.filter((item) => typeof item === "string" && item.trim() !== "").map((item) => item.trim());
}

function screenshotTimestampFromLinkItem(item) {
    const filename = typeof item?.filename === "string" && item.filename.trim() !== "" ? item.filename : extractFilenameFromURL(item?.url);
    const match = /^(\d{2})h(\d{2})m(\d{2})s(?:-\d+)?\.(?:png|jpe?g)$/i.exec(filename.trim());
    if (!match) {
        return "";
    }
    return `${match[1]}:${match[2]}:${match[3]}`;
}

function normalizePositiveInteger(value) {
    const number = Number.parseInt(`${value ?? ""}`.trim(), 10);
    if (!Number.isFinite(number) || number <= 0) {
        return 0;
    }
    return number;
}

function extractFilenameFromURL(url) {
    if (typeof url !== "string" || url.trim() === "") {
        return "";
    }
    try {
        const parsed = new URL(url);
        const pathname = parsed.pathname || "";
        const segments = pathname.split("/").filter(Boolean);
        return segments.length > 0 ? decodeURIComponent(segments[segments.length - 1]) : "";
    } catch {
        return "";
    }
}

function isLossyFilename(filename, lossyNames) {
    const normalizedFilename = typeof filename === "string" ? filename.trim().toLowerCase() : "";
    if (normalizedFilename === "" || !Array.isArray(lossyNames) || lossyNames.length === 0) {
        return false;
    }

    return lossyNames.some((lossyName) => normalizedFilename === lossyName || normalizedFilename.endsWith(`_${lossyName}`));
}

function normalizeTargetPath(value) {
    return typeof value === "string" ? value.trim() : "";
}

function isTerminalTaskStatus(status) {
    return status === "succeeded" || status === "failed" || status === "canceled";
}

function buildAsyncJobError(job = {}) {
    const canceled = job?.status === "canceled";
    const error = new Error(job?.error || (canceled ? "任务已取消。" : "任务失败。"));
    error.canceled = canceled;
    error.terminal = true;
    if (typeof job?.logs === "string" && job.logs.trim() !== "") {
        error.logs = job.logs;
    }
    if (Array.isArray(job?.logEntries) && job.logEntries.length > 0) {
        error.logEntries = job.logEntries;
    }
    return error;
}

function sleep(ms) {
    return new Promise((resolve) => {
        setTimeout(resolve, ms);
    });
}

function buildInfoProgressMessage(label, status) {
    switch (status) {
        case "canceled":
            return `${label} 任务已取消。`;
        case "succeeded":
            return `${label} 任务已完成。`;
        case "canceling":
            return `${label} 任务取消中...`;
        case "running":
            return `${label} 任务已提交，正在后台生成...`;
        case "pending":
        default:
            return `${label} 任务已提交，等待执行...`;
    }
}

function buildDownloadProgressMessage(status) {
    switch (status) {
        case "canceled":
            return "截图任务已取消。";
        case "succeeded":
            return "截图已生成。";
        case "canceling":
            return "截图任务取消中...";
        case "running":
            return "正在生成截图...";
        case "pending":
        default:
            return "截图任务已提交，等待执行...";
    }
}

function buildLinkProgressMessage(action, status) {
    const label = linkTaskLabel(action);
    switch (status) {
        case "canceled":
            return `${label}任务已取消。`;
        case "succeeded":
            return `${label}任务已完成。`;
        case "canceling":
            return `${label}任务取消中...`;
        case "running":
            return action === "rerender-jpg" ? "正在重拍 JPG 并上传..." : "正在生成截图并上传...";
        case "pending":
        default:
            return action === "rerender-jpg" ? "JPG 重拍任务已提交，等待执行..." : "截图任务已提交，等待执行...";
    }
}

function buildTorrentProgressMessage(status, progress = null) {
    const normalizedProgress = normalizeTaskProgressPayload(progress);
    switch (status) {
        case "canceled":
            return "制种任务已取消。";
        case "succeeded":
            return "种子已生成。";
        case "canceling":
            return "制种任务取消中...";
        case "running":
            return normalizedProgress?.detail || "正在制作种子...";
        case "pending":
        default:
            return "制种任务已提交，等待执行...";
    }
}

function linkTaskLabel(action) {
    switch (action) {
        case "append-links":
            return "附加图床";
        case "rerender-jpg":
            return "JPG 重拍";
        default:
            return "图床";
    }
}

function resolveLinkCanceledNotice(action) {
    switch (action) {
        case "append-links":
            return "附加图床任务已取消。";
        case "rerender-jpg":
            return "JPG 重拍任务已取消。";
        default:
            return "图床任务已取消。";
    }
}

function resolveTaskProgress(progress, fallback) {
    return normalizeTaskProgressPayload(progress) || normalizeTaskProgressPayload(fallback);
}

function buildInfoFallbackProgress(label, status) {
    if (label === "BDInfo") {
        return buildFallbackTaskProgress(status, "生成 BDInfo", "正在生成 BDInfo 报告。");
    }
    return buildFallbackTaskProgress(status, "分析媒体信息", "正在分析媒体信息。");
}

function buildDownloadFallbackProgress(status) {
    return buildScreenshotFallbackTaskProgress(status, "生成截图", "正在生成截图文件。");
}

function buildLinkFallbackProgress(status) {
    return buildScreenshotFallbackTaskProgress(status, "上传图床", "正在生成截图并上传图床。");
}

function buildContactSheetProgressMessage(status) {
    switch (status) {
        case "succeeded":
            return "合图已生成。";
        case "failed":
            return "合图生成失败。";
        case "canceled":
            return "合图任务已取消。";
        case "canceling":
            return "合图任务取消中...";
        case "pending":
            return "合图任务已提交，等待执行...";
        default:
            return "正在生成合图...";
    }
}

function buildContactSheetFallbackProgress(status) {
    return buildScreenshotFallbackTaskProgress(status, "生成合图", "正在生成合图。");
}

function buildTorrentFallbackProgress(status) {
    return buildFallbackTaskProgress(status, "制作种子", "正在制作种子。");
}

function buildFallbackTaskProgress(status, runningStage, runningDetail) {
    switch (status) {
        case "succeeded":
            return { percent: 100, stage: "已完成", detail: "任务执行完成。", indeterminate: false };
        case "failed":
            return { percent: 100, stage: "已失败", detail: "任务执行失败。", indeterminate: false };
        case "canceled":
            return { percent: 100, stage: "已取消", detail: "任务已取消。", indeterminate: false };
        case "canceling":
            return { percent: 94, stage: "正在停止", detail: "任务取消中...", indeterminate: true };
        case "running":
            return { percent: 12, stage: runningStage, detail: runningDetail, indeterminate: true };
        case "pending":
        default:
            return { percent: 6, stage: "等待开始", detail: "任务已提交，等待执行。", indeterminate: true };
    }
}

function buildScreenshotFallbackTaskProgress(status, runningStage, runningDetail) {
    switch (status) {
        case "succeeded":
            return { percent: 100, stage: "已完成", detail: "任务执行完成。", indeterminate: false };
        case "failed":
            return { percent: 100, stage: "已失败", detail: "任务执行失败。", indeterminate: false };
        case "canceled":
            return { percent: 100, stage: "已取消", detail: "任务已取消。", indeterminate: false };
        case "canceling":
            return { percent: 94, stage: "正在停止", detail: "任务取消中...", indeterminate: true };
        case "running":
            return { percent: 0, stage: runningStage, detail: runningDetail, indeterminate: true };
        case "pending":
        default:
            return { percent: 0, stage: "等待开始", detail: "任务已提交，等待执行。", indeterminate: true };
    }
}

function normalizeTaskProgressPayload(progress) {
    if (!progress || typeof progress !== "object") {
        return null;
    }

    const percent = Number.isFinite(progress.percent) ? Math.min(100, Math.max(0, Number(progress.percent))) : 0;
    const stage = typeof progress.stage === "string" ? progress.stage : "";
    const detail = typeof progress.detail === "string" ? progress.detail : "";
    const current = Number.isFinite(progress.current) && progress.current > 0 ? Math.round(progress.current) : 0;
    const total = Number.isFinite(progress.total) && progress.total > 0 ? Math.round(progress.total) : 0;
    const indeterminate = progress.indeterminate === true;
    const submittedAt = Number.isFinite(progress.submittedAt) && progress.submittedAt > 0 ? progress.submittedAt : 0;

    if (percent === 0 && stage === "" && detail === "" && current === 0 && total === 0 && !indeterminate) {
        return null;
    }

    return {
        percent,
        stage,
        detail,
        current,
        total,
        indeterminate,
        submittedAt,
    };
}

function resolveTaskErrorMessage(err, notFoundMessage) {
    if (isMissingTaskError(err)) {
        return notFoundMessage;
    }
    return err?.message || "请求失败。";
}

function isMissingTaskError(err) {
    const message = typeof err?.message === "string" ? err.message.trim().toLowerCase() : "";
    return message === "job not found" || message.includes("not found");
}

function formatConsoleLogLines(logs) {
    const normalized = `${logs}`.replaceAll("\r\n", "\n").replaceAll("\r", "\n");
    return normalized
        .split("\n")
        .filter((line) => line.trim() !== "" && !isInternalProgressLog(line))
        .map((line) => (hasTimePrefix(line) ? line : `[${formatConsoleTime(new Date())}] ${line}`));
}

function formatStructuredConsoleLogLine(entry) {
    const message = typeof entry?.message === "string" ? entry.message : "";
    const timestamp = formatStructuredConsoleTimestamp(entry?.timestamp);
    if (timestamp === "") {
        return message;
    }
    if (message === "") {
        return `[${timestamp}]`;
    }
    return `[${timestamp}] ${message}`;
}

function hasTimePrefix(line) {
    return /^\[\d{2}:\d{2}:\d{2}\]\s/.test(line);
}

function isInternalProgressLog(line) {
    return typeof line === "string" && line.trim().startsWith("[进度]");
}

function formatConsoleTime(value) {
    return new Intl.DateTimeFormat("zh-CN", {
        hour: "2-digit",
        minute: "2-digit",
        second: "2-digit",
        hour12: false,
    }).format(value);
}

function formatStructuredConsoleTimestamp(value) {
    if (typeof value !== "string") {
        return "";
    }
    const trimmed = value.trim();
    if (trimmed === "") {
        return "";
    }
    if (/^\d{2}:\d{2}:\d{2}$/.test(trimmed)) {
        return trimmed;
    }
    const parsed = new Date(trimmed);
    if (Number.isNaN(parsed.getTime())) {
        return trimmed;
    }
    return formatConsoleTime(parsed);
}
