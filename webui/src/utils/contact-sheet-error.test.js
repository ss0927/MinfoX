import assert from "node:assert/strict";
import test from "node:test";

import { contactSheetErrorMessage } from "./contact-sheet-error.js";

test("contactSheetErrorMessage shows backend JSON error detail", async () => {
    const resp = new Response(JSON.stringify({ ok: false, error: "合图生成失败: 引擎截帧失败: Invalid data" }), {
        status: 500,
        headers: { "Content-Type": "application/json" },
    });
    assert.equal(await contactSheetErrorMessage(resp), "合图生成失败: 引擎截帧失败: Invalid data");
});

test("contactSheetErrorMessage keeps status and text for non-JSON proxy errors", async () => {
    const resp = new Response("<html><body><h1>502 Bad Gateway</h1></body></html>", { status: 502 });
    assert.equal(await contactSheetErrorMessage(resp), "合图生成失败（HTTP 502）：502 Bad Gateway");
});

test("contactSheetErrorMessage falls back with status for empty body", async () => {
    const resp = new Response("", { status: 500 });
    assert.equal(await contactSheetErrorMessage(resp), "合图生成失败（HTTP 500）");
});
