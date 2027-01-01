import { computed, onBeforeUnmount, ref, watch } from "vue";
import { estimateRemainingSeconds, formatDuration } from "../utils/progress-eta.js";

const SAMPLE_WINDOW_MS = 90_000;

// Tracks percent samples from a progress getter and exposes a
// human-readable "已用时 / 预计还需" label, ticking once a second.
export function useProgressEta(getPercent, getActive, getDeterminate = () => true) {
    const samples = ref([]);
    const startedAt = ref(null);
    const now = ref(Date.now());
    let timer = null;

    const record = (percent) => {
        const t = Date.now();
        now.value = t;
        if (startedAt.value === null) {
            startedAt.value = t;
        }
        const list = samples.value;
        const last = list[list.length - 1];
        if (last && percent < last.p - 0.5) {
            // New task (progress went backwards): start over.
            samples.value = [{ t, p: percent }];
            startedAt.value = t;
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
        () => [getPercent(), getActive()],
        ([percent, active]) => {
            if (!active) {
                samples.value = [];
                startedAt.value = null;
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
    onBeforeUnmount(() => clearInterval(timer));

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
