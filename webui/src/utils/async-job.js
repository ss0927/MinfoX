// 异步任务轮询的网络容错：移动网络切换、熄屏、切后台时 fetch 会直接抛
// TypeError("Failed to fetch")，这不代表后台任务失败。只要服务端没有明确
// 返回 404（任务不存在/已过期）或 failed/canceled 终态，就退避重试；
// 调用方据此保留 localStorage 里的 activeTask，刷新后还能继续恢复。

export const ASYNC_JOB_RETRY_WINDOW_MS = 30 * 60 * 1000;

export function isExpiredTaskError(err) {
    return err?.status === 404;
}

// 只有明确终态（failed/canceled）或 404 过期才允许清掉 activeTask；
// 网络错误、5xx、网关超时等都必须保留，任务可能仍在后台运行或已成功。
export function shouldClearActiveTask(err) {
    return err?.terminal === true || isExpiredTaskError(err);
}

function defaultSleep(ms) {
    return new Promise((resolve) => setTimeout(resolve, ms));
}

// 单次状态读取的退避重试：间隔 1s→2s→4s→5s 封顶，
// 在 retryWindowMs 内持续重试；404 立即抛出，不重试。
export async function fetchJobWithRetry(fetchJob, jobId, options = {}) {
    const sleep = options.sleep || defaultSleep;
    const now = options.now || Date.now;
    const retryWindowMs = options.retryWindowMs ?? ASYNC_JOB_RETRY_WINDOW_MS;
    let failureStartedAt = 0;
    let consecutiveFailures = 0;

    for (;;) {
        try {
            return await fetchJob(jobId);
        } catch (err) {
            if (isExpiredTaskError(err)) {
                throw err;
            }
            if (failureStartedAt === 0) {
                failureStartedAt = now();
            }
            if (now() - failureStartedAt > retryWindowMs) {
                throw err;
            }
            consecutiveFailures += 1;
            const delay = Math.min(1000 * 2 ** (consecutiveFailures - 1), 5000);
            if (typeof options.onRetry === "function") {
                options.onRetry(err, consecutiveFailures, delay);
            }
            await sleep(delay);
        }
    }
}

// 轮询直到任务进入终态。pending/running/canceling 继续等；
// succeeded 返回 job；failed/canceled/未知状态抛 terminal 错误。
export async function waitForAsyncJob(fetchJob, jobId, options = {}) {
    const sleep = options.sleep || defaultSleep;
    let printedLogCount = 0;

    for (;;) {
        const job = await fetchJobWithRetry(fetchJob, jobId, options);
        const logEntries = Array.isArray(job.logEntries) ? job.logEntries : [];
        if (logEntries.length > printedLogCount && typeof options.onLogEntries === "function") {
            options.onLogEntries(logEntries.slice(printedLogCount));
        }
        printedLogCount = Math.max(printedLogCount, logEntries.length);

        if (typeof options.onProgress === "function") {
            options.onProgress(job);
        }

        switch (job.status) {
            case "pending":
            case "running":
                await sleep(1000);
                continue;
            case "canceling":
                await sleep(500);
                continue;
            case "succeeded":
                return job;
            case "canceled":
            case "failed":
            default: {
                const buildError = options.buildTerminalError || defaultTerminalError;
                const error = buildError(job);
                error.logEntriesPrinted = logEntries.length > 0 && printedLogCount >= logEntries.length;
                throw error;
            }
        }
    }
}

function defaultTerminalError(job = {}) {
    const canceled = job?.status === "canceled";
    const error = new Error(job?.error || (canceled ? "任务已取消。" : "任务失败。"));
    error.canceled = canceled;
    error.terminal = true;
    return error;
}
