// Estimate remaining time from (time, percent) samples.
// Uses the progress rate over the sample window so it also works
// when the page is reopened mid-task.
export function estimateRemainingSeconds(samples, nowMs) {
    if (!Array.isArray(samples) || samples.length < 2) {
        return null;
    }
    const first = samples[0];
    const last = samples[samples.length - 1];
    const elapsedSec = (last.t - first.t) / 1000;
    const gained = last.p - first.p;
    if (elapsedSec < 3 || gained < 1) {
        return null;
    }
    if (last.p >= 100) {
        return 0;
    }
    // 停滞时间算进速率：进度停住时预计剩余只会变长，不能越估越短。
    const stalledSec = Math.max(0, (nowMs - last.t) / 1000);
    const ratePerSec = gained / (elapsedSec + stalledSec);
    if (!(ratePerSec > 0)) {
        return null;
    }
    return Math.max(0, (100 - last.p) / ratePerSec);
}

export function formatDuration(totalSeconds) {
    if (!Number.isFinite(totalSeconds) || totalSeconds < 0) {
        return "";
    }
    const seconds = Math.round(totalSeconds);
    if (seconds < 60) {
        return `${seconds} 秒`;
    }
    const minutes = Math.floor(seconds / 60);
    const rest = seconds % 60;
    if (minutes < 60) {
        return rest > 0 ? `${minutes} 分 ${rest} 秒` : `${minutes} 分钟`;
    }
    const hours = Math.floor(minutes / 60);
    const restMinutes = minutes % 60;
    return restMinutes > 0 ? `${hours} 小时 ${restMinutes} 分` : `${hours} 小时`;
}
