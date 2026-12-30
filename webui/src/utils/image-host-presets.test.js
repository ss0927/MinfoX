import assert from "node:assert/strict";
import test from "node:test";
import { applyImageHostPreset, normalizeImageHostPreset } from "./image-host-presets.js";

test("chevereto preset fills source/key/image.url and keeps api url and key", () => {
    const next = applyImageHostPreset({ apiURL: "https://freeimage.host/api/1/upload", key: "k" }, "chevereto");
    assert.deepEqual(next, {
        apiURL: "https://freeimage.host/api/1/upload",
        key: "k",
        preset: "chevereto",
        fileField: "source",
        keyMode: "form",
        keyField: "key",
        urlPath: "image.url",
    });
});

test("lsky and easyimages presets fill their fields", () => {
    const lsky = applyImageHostPreset({}, "lsky");
    assert.equal(lsky.fileField, "file");
    assert.equal(lsky.keyMode, "bearer");
    assert.equal(lsky.urlPath, "data.links.url");

    const easy = applyImageHostPreset({}, "easyimages");
    assert.equal(easy.fileField, "image");
    assert.equal(easy.keyMode, "form");
    assert.equal(easy.keyField, "token");
    assert.equal(easy.urlPath, "url");
});

test("unknown preset falls back to generic manual defaults", () => {
    assert.equal(normalizeImageHostPreset("nope"), "generic");
    const next = applyImageHostPreset({ apiURL: "https://x.example.com/up" }, "nope");
    assert.equal(next.preset, "generic");
    assert.equal(next.fileField, "file");
    assert.equal(next.urlPath, "");
});
