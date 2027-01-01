import assert from "node:assert/strict";
import test from "node:test";
import { estimateRemainingSeconds, formatDuration } from "./progress-eta.js";

test("estimates remaining from progress rate", () => {
    const samples = [
        { t: 0, p: 10 },
        { t: 10000, p: 30 },
    ];
    // 20% in 10s -> 70% left = 35s
    assert.equal(estimateRemainingSeconds(samples, 10000), 35);
});

test("stalled progress makes remaining longer, not shorter", () => {
    const samples = [
        { t: 0, p: 10 },
        { t: 10000, p: 30 },
    ];
    // 停滞 10s 后有效速率减半，剩余从 35s 涨到 70s，不能越估越短。
    assert.equal(estimateRemainingSeconds(samples, 20000), 70);
});

test("needs enough samples and progress", () => {
    assert.equal(estimateRemainingSeconds([], 0), null);
    assert.equal(estimateRemainingSeconds([{ t: 0, p: 10 }], 0), null);
    assert.equal(
        estimateRemainingSeconds(
            [
                { t: 0, p: 10 },
                { t: 1000, p: 11 },
            ],
            1000,
        ),
        null,
    );
    assert.equal(
        estimateRemainingSeconds(
            [
                { t: 0, p: 10 },
                { t: 10000, p: 10.5 },
            ],
            10000,
        ),
        null,
    );
});

test("done at 100 percent", () => {
    assert.equal(
        estimateRemainingSeconds(
            [
                { t: 0, p: 50 },
                { t: 10000, p: 100 },
            ],
            10000,
        ),
        0,
    );
});

test("formats durations", () => {
    assert.equal(formatDuration(5), "5 秒");
    assert.equal(formatDuration(90), "1 分 30 秒");
    assert.equal(formatDuration(120), "2 分钟");
    assert.equal(formatDuration(3900), "1 小时 5 分");
    assert.equal(formatDuration(-1), "");
});
