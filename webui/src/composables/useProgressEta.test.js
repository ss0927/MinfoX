import assert from "node:assert/strict";
import { test } from "node:test";
import { effectScope, nextTick, ref } from "vue";
import { useProgressEta } from "./useProgressEta.js";

test("elapsed counts from submission time after page refresh", async (t) => {
    const now = 1_700_000_000_000;
    t.mock.method(Date, "now", () => now);
    const percent = ref(85);
    const submittedAt = ref(now - 5 * 60 * 1000);
    const scope = effectScope();
    t.after(() => scope.stop());
    const { etaText } = scope.run(() =>
        useProgressEta(() => percent.value, () => true, () => true, () => submittedAt.value),
    );
    await nextTick();
    // 刷新重开页面时任务已提交 5 分钟，已用时不能从打开页面重新算成几秒。
    assert.match(etaText.value, /^已用时 5 分钟/);
});

test("switching to next queued task restarts elapsed from its submission", async (t) => {
    const now = 1_700_000_000_000;
    t.mock.method(Date, "now", () => now);
    const percent = ref(90);
    const submittedAt = ref(now - 10 * 60 * 1000);
    const scope = effectScope();
    t.after(() => scope.stop());
    const { etaText } = scope.run(() =>
        useProgressEta(() => percent.value, () => true, () => true, () => submittedAt.value),
    );
    await nextTick();
    assert.match(etaText.value, /^已用时 10 分钟/);

    // 下一个排队任务开始：提交于 2 分钟前（含排队等待），进度从头。
    submittedAt.value = now - 2 * 60 * 1000;
    percent.value = 5;
    await nextTick();
    assert.match(etaText.value, /^已用时 2 分钟/);
});

test("without submission time elapsed falls back to first progress sighting", async (t) => {
    const now = 1_700_000_000_000;
    t.mock.method(Date, "now", () => now);
    const scope = effectScope();
    t.after(() => scope.stop());
    const { etaText } = scope.run(() => useProgressEta(() => 10, () => true));
    await nextTick();
    assert.match(etaText.value, /^已用时 0 秒/);
});
