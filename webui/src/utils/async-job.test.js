import assert from "node:assert/strict";
import { test } from "node:test";
import { fetchJobWithRetry, shouldClearActiveTask, waitForAsyncJob } from "./async-job.js";

const noSleep = async () => {};

test("polling retries network failures with backoff until the job succeeds", async () => {
    const delays = [];
    let calls = 0;
    const fetchJob = async () => {
        calls += 1;
        if (calls <= 3) {
            throw new TypeError("Failed to fetch");
        }
        if (calls === 4) {
            return { status: "running" };
        }
        return { status: "succeeded", previewURL: "/preview" };
    };

    const job = await waitForAsyncJob(fetchJob, "sheet-job", {
        sleep: async (ms) => delays.push(ms),
    });

    assert.equal(job.status, "succeeded");
    assert.equal(calls, 5);
    // 三次网络失败退避递增，随后 running 的常规轮询间隔 1s。
    assert.deepEqual(delays, [1000, 2000, 4000, 1000]);
});

test("polling also retries gateway errors instead of giving up", async () => {
    let calls = 0;
    const fetchJob = async () => {
        calls += 1;
        if (calls === 1) {
            const err = new Error("Bad Gateway");
            err.status = 502;
            throw err;
        }
        return { status: "succeeded" };
    };

    const job = await waitForAsyncJob(fetchJob, "sheet-job", { sleep: noSleep });
    assert.equal(job.status, "succeeded");
    assert.equal(calls, 2);
});

test("404 expired jobs are not retried and clear the active task", async () => {
    let calls = 0;
    const fetchJob = async () => {
        calls += 1;
        const err = new Error("job not found");
        err.status = 404;
        throw err;
    };

    await assert.rejects(waitForAsyncJob(fetchJob, "gone", { sleep: noSleep }), (err) => {
        assert.equal(err.status, 404);
        assert.equal(shouldClearActiveTask(err), true);
        return true;
    });
    assert.equal(calls, 1);
});

test("failed job status is terminal and clears the active task", async () => {
    const fetchJob = async () => ({ status: "failed", error: "boom" });
    await assert.rejects(waitForAsyncJob(fetchJob, "sheet-job", { sleep: noSleep }), (err) => {
        assert.equal(err.terminal, true);
        assert.equal(shouldClearActiveTask(err), true);
        return true;
    });
});

test("network errors never clear the active task, even after the retry window", async () => {
    assert.equal(shouldClearActiveTask(new TypeError("Failed to fetch")), false);
    const gateway = new Error("Gateway Timeout");
    gateway.status = 504;
    assert.equal(shouldClearActiveTask(gateway), false);

    let clock = 0;
    let calls = 0;
    const fetchJob = async () => {
        calls += 1;
        throw new TypeError("Failed to fetch");
    };
    await assert.rejects(
        fetchJobWithRetry(fetchJob, "sheet-job", {
            sleep: async (ms) => {
                clock += ms;
            },
            now: () => clock,
            retryWindowMs: 3000,
        }),
        (err) => {
            // 重试窗口耗尽后仍是网络错误：调用方必须保留 activeTask，
            // 刷新/回到页面时继续恢复，而不是当作任务失败清掉。
            assert.equal(shouldClearActiveTask(err), false);
            return true;
        },
    );
    assert.ok(calls > 1);
});
