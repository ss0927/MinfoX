import assert from "node:assert/strict";
import { afterEach, beforeEach, test } from "node:test";
import { loadAppState, saveAppState } from "./storage.js";

const previousWindow = globalThis.window;
let values;

beforeEach(() => {
    values = new Map();
    globalThis.window = {
        localStorage: {
            getItem: (key) => values.get(key) ?? null,
            setItem: (key, value) => values.set(key, value),
            removeItem: (key) => values.delete(key),
        },
    };
});

afterEach(() => {
    if (previousWindow === undefined) {
        delete globalThis.window;
    } else {
        globalThis.window = previousWindow;
    }
});

test("new and existing preferences default to automatic screenshot dimensions", () => {
    assert.equal(loadAppState().screenshotSizeMode, "auto");
    values.set("minfo:webui:state:v1", JSON.stringify({ screenshotVariant: "jpg" }));
    const state = loadAppState();
    assert.equal(state.screenshotSizeMode, "auto");
    assert.equal(state.screenshotVariant, "jpg");
});

test("all screenshot size modes survive saving and reloading", () => {
    for (const screenshotSizeMode of ["auto", "original"]) {
        saveAppState({ ...loadAppState(), screenshotSizeMode });
        assert.equal(loadAppState().screenshotSizeMode, screenshotSizeMode);
    }
});

test("invalid saved screenshot size modes fall back to automatic", () => {
    for (const screenshotSizeMode of ["invalid", "display"]) {
        values.set("minfo:webui:state:v1", JSON.stringify({ screenshotSizeMode }));
        assert.equal(loadAppState().screenshotSizeMode, "auto");
    }
});

test("HDR conversion can remain disabled after saving and reloading", () => {
    assert.equal(loadAppState().screenshotHDRProcessor, "libplacebo");
    for (const screenshotHDRProcessor of ["off", "zscale", "libplacebo"]) {
        saveAppState({ ...loadAppState(), screenshotHDRProcessor });
        assert.equal(loadAppState().screenshotHDRProcessor, screenshotHDRProcessor);
    }
    values.set("minfo:webui:state:v1", JSON.stringify({ screenshotHDRProcessor: "invalid" }));
    assert.equal(loadAppState().screenshotHDRProcessor, "libplacebo");
});

test("contact sheet active task and last result survive saving and reloading", async () => {
    const { loadActiveTask, loadLastTaskResults, saveActiveTask, saveLastTaskResult } = await import("./storage.js");
    saveActiveTask({
        jobType: "contact-sheet",
        action: "contact-sheet",
        panel: "contact-sheet",
        jobId: "sheet-job",
        logLabel: "contact sheet",
        sourcePath: "/media/video.mkv",
        createdAt: 123,
    });
    assert.equal(loadActiveTask().jobId, "sheet-job");
    assert.equal(loadActiveTask().jobType, "contact-sheet");

    saveLastTaskResult({ kind: "contact-sheet", jobId: "sheet-job", label: "合图", finishedAt: 456, sourcePath: "/media/video.mkv" });
    assert.equal(loadLastTaskResults()["contact-sheet"].jobId, "sheet-job");
});

test("custom image host config survives saving and reloading", () => {
    assert.equal(loadAppState().imageHostProvider, "pixhost");
    saveAppState({
        ...loadAppState(),
        imageHostProvider: "custom",
        customImageHost: { preset: "generic", apiURL: "https://img.example.com/api/upload", key: "k1", fileField: "source", keyMode: "bearer", keyField: "token", urlPath: "image.url" },
    });
    const state = loadAppState();
    assert.equal(state.imageHostProvider, "custom");
    assert.deepEqual(state.customImageHost, { preset: "generic", apiURL: "https://img.example.com/api/upload", key: "k1", fileField: "source", keyMode: "bearer", keyField: "token", urlPath: "image.url" });

    // 预设参数以预设为准，旧缓存字段不一致时自动纠正。
    saveAppState({
        ...loadAppState(),
        customImageHost: { preset: "chevereto", apiURL: "https://freeimage.host/api/1/upload", key: "k2", fileField: "file", keyMode: "bearer", keyField: "token", urlPath: "" },
    });
    assert.deepEqual(loadAppState().customImageHost, { preset: "chevereto", apiURL: "https://freeimage.host/api/1/upload", key: "k2", fileField: "source", keyMode: "form", keyField: "key", urlPath: "image.url" });
});

test("contact sheet count only accepts fixed presets", async () => {
    const { normalizeContactSheetCount } = await import("./storage.js");
    for (const preset of [12, 16, 20, 24, 32]) {
        assert.equal(normalizeContactSheetCount(preset), preset);
        saveAppState({ ...loadAppState(), contactSheetCount: preset });
        assert.equal(loadAppState().contactSheetCount, preset);
    }
    for (const invalid of [31, 0, 100, "abc", undefined]) {
        assert.equal(normalizeContactSheetCount(invalid), 20);
    }
});
