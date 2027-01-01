import { computed, onScopeDispose, ref, watch } from "vue";
import { estimateRemainingSeconds, formatDuration } from "../utils/progress-eta.js";

const SAMPLE_WINDOW_MS = 90_000;

// Tracks percent samples from a progress getter and exposes a
// human-readable "已用时 / 预计还需" label, ticking once a second.
// 已用时按任务提交时间（getSubmittedAt）算：刷新/重开页面恢复任务时
// 不从打开页面那一刻重新计时。没有提交时间时退回首次看到进度的时刻。
export function useProgressEta(getPercent, getActive, getDeterminate = () => true, getSubmittedAt = () => 0) {
    const samples = ref([]);
    const startedAt = ref(null);
    let trackedSubmittedAt = 0;
    const now = ref(Date.now());
    let timer = null;

    const record = (percent) => {
        const t = Date.now();
        now.value = t;
        const submittedAt = Number(getSubmittedAt()) || 0;
        if (submittedAt > 0 && submittedAt !== trackedSubmittedAt) {
            // 新任务（或刷新后恢复的任务）：已用时从提交时间算，
            // 采样清掉，避免上一个任务的进度污染预计剩余。
            trackedSubmittedAt = submittedAt;
            startedAt.value = Math.min(submittedAt, t);
            samples.value = [{ t, p: percent }];
            return;
        }
        if (startedAt.value === null) {
            startedAt.value = t;
        }
        const list = samples.value;
        const last = list[list.length - 1];
        if (last && percent < last.p - 0.5) {
            // Progress went backwards: reset ETA samples. With a known
            // submission time the elapsed clock keeps running from it;
            // without one, treat it as a new task and restart the clock.
            samples.value = [{ t, p: percent }];
            if (trackedSubmittedAt === 0) {
                startedAt.value = t;
            }
            return;
        }
        if (!last || percent !== last.p) {
            list.push({ t, p: percent });
        }
        samples.value = list.filter((s) => t - s.t <= SAMPLE_WINDOW_MS);
        if (samples.value.length === 0) {
            samples.value = [{ t, p: percent }];
        }
    };

    watch(
        () => [getPercent(), getActive(), Number(getSubmittedAt()) || 0],
        ([percent, active]) => {
            if (!active) {
                samples.value = [];
                startedAt.value = null;
                trackedSubmittedAt = 0;
                return;
            }
            if (Number.isFinite(percent)) {
                record(Math.min(100, Math.max(0, percent)));
            }
        },
        { immediate: true },
    );

    timer = setInterval(() => {
        now.value = Date.now();
    }, 1000);
    onScopeDispose(() => clearInterval(timer));

    const etaText = computed(() => {
        if (!getActive() || startedAt.value === null) {
            return "";
        }
        const elapsed = formatDuration((now.value - startedAt.value) / 1000);
        const percent = getPercent();
        if (!Number.isFinite(percent) || percent >= 100) {
            return elapsed ? `已用时 ${elapsed}` : "";
        }
        if (!getDeterminate()) {
            // 进度本身是不确定的（准备/拼接阶段），只报已用时，不瞎估剩余。
            return elapsed ? `已用时 ${elapsed}` : "";
        }
        const remaining = estimateRemainingSeconds(samples.value, now.value);
        if (remaining === null) {
            return elapsed ? `已用时 ${elapsed} · 预计时间计算中` : "";
        }
        if (remaining <= 1) {
            return `已用时 ${elapsed} · 即将完成`;
        }
        return `已用时 ${elapsed} · 预计还需约 ${formatDuration(remaining)}`;
    });

    return { etaText };
}
