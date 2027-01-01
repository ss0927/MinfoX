import assert from "node:assert/strict";
import test from "node:test";
import {
    createQueueEntry,
    findDuplicateQueueEntry,
    normalizeQueueEntries,
    normalizeQueueEntry,
    pickNextQueueEntry,
    pruneQueueEntries,
    queuePosition,
    queueStatusLabel,
    shouldShowQueueList,
} from "./task-queue.js";

test("single entry hides list, batch shows list", () => {
    const a = createQueueEntry({ action: "download-shots", sourcePath: "downloads/A.mp4", now: 1000 });
    assert.equal(shouldShowQueueList([]), false);
    assert.equal(shouldShowQueueList([a]), false);
    const b = createQueueEntry({ action: "contact-sheet", sourcePath: "downloads/B.mp4", now: 2000 });
    assert.equal(shouldShowQueueList([a, b]), true);
    assert.equal(a.fileName, "A.mp4");
    assert.equal(a.label, "截图");
});

test("queue position counts active tasks ahead", () => {
    const a = { ...createQueueEntry({ action: "download-shots", sourcePath: "A.mp4" }), status: "running" };
    const b = createQueueEntry({ action: "download-shots", sourcePath: "B.mp4" });
    const c = createQueueEntry({ action: "output-links", sourcePath: "C.mp4" });
    const entries = [a, b, c];
    assert.equal(queuePosition(entries, b.id), 1);
    assert.equal(queuePosition(entries, c.id), 2);
    assert.equal(queueStatusLabel(entries, c), "排队中 · 前面 2 个");
    assert.equal(queueStatusLabel(entries, a), "运行中");
});

test("duplicate active submission detected, append exempt", () => {
    const a = createQueueEntry({ action: "download-shots", sourcePath: "A.mp4" });
    assert.equal(findDuplicateQueueEntry([a], "download-shots", "A.mp4")?.id, a.id);
    assert.equal(findDuplicateQueueEntry([a], "download-shots", "B.mp4"), null);
    assert.equal(findDuplicateQueueEntry([a], "append-links", "A.mp4"), null);
    const done = { ...a, status: "succeeded", finishedAt: Date.now() };
    assert.equal(findDuplicateQueueEntry([done], "download-shots", "A.mp4"), null);
});

test("prune keeps active, drops finished older than ttl", () => {
    const now = 10 * 60 * 60 * 1000;
    const running = { ...createQueueEntry({ action: "download-shots", sourcePath: "A.mp4" }), status: "running" };
    const fresh = { ...createQueueEntry({ action: "download-shots", sourcePath: "B.mp4" }), status: "succeeded", finishedAt: now - 1000 };
    const stale = { ...createQueueEntry({ action: "download-shots", sourcePath: "C.mp4" }), status: "failed", finishedAt: now - 2 * 60 * 60 * 1000 };
    assert.deepEqual(pruneQueueEntries([running, fresh, stale], now).map((e) => e.fileName), ["A.mp4", "B.mp4"]);
});

test("normalize rejects unknown action and fills filename", () => {
    assert.equal(normalizeQueueEntry({ id: "x", action: "nope" }), null);
    const entry = normalizeQueueEntry({ id: "x", action: "output-links", sourcePath: "downloads/D/E.mkv", status: "running", jobId: "j1" });
    assert.equal(entry.fileName, "E.mkv");
    assert.equal(entry.label, "图床链接");
    assert.equal(entry.jobId, "j1");
});

test("refresh recovery: queued does not jump ahead of running", () => {
    const a = { ...createQueueEntry({ action: "download-shots", sourcePath: "A.mp4" }), status: "running", jobId: "j1" };
    const b = createQueueEntry({ action: "download-shots", sourcePath: "B.mp4" });
    assert.equal(pickNextQueueEntry([a, b]).id, a.id);
    assert.equal(queueStatusLabel([a, b], b), "排队中 · 前面 1 个");
});

test("normalize keeps only earliest running, demotes rest to queued keeping jobId", () => {
    const a = { ...createQueueEntry({ action: "download-shots", sourcePath: "A.mp4" }), status: "running", jobId: "j1" };
    const b = { ...createQueueEntry({ action: "download-shots", sourcePath: "B.mp4" }), status: "running", jobId: "j2" };
    const c = { ...createQueueEntry({ action: "download-shots", sourcePath: "C.mp4" }), status: "running", jobId: "" };
    const out = normalizeQueueEntries([a, b, c]);
    assert.deepEqual(out.map((e) => e.status), ["running", "queued", "queued"]);
    assert.equal(out[1].jobId, "j2");
    assert.equal(pickNextQueueEntry(out).id, a.id);
});
