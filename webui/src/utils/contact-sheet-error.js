// contactSheetErrorMessage 从合图接口失败响应中提取可展示的详情。
// 后端正常返回 JSON { error }；反向代理超时等场景可能返回纯文本或 HTML，
// 此时保留状态码与简短文本，避免只显示笼统的“合图生成失败”。
export async function contactSheetErrorMessage(resp) {
    const fallback = `合图生成失败（HTTP ${resp.status}）`;
    let text = "";
    try {
        text = await resp.text();
    } catch {
        return fallback;
    }
    text = text.trim();
    if (!text) return fallback;

    try {
        const data = JSON.parse(text);
        const detail = [data?.error, data?.message, data?.detail]
            .find((value) => typeof value === "string" && value.trim());
        if (detail) return detail.trim();
    } catch {
        // 非 JSON 响应走下面的纯文本提取。
    }

    const plain = text
        .replace(/<script[\s\S]*?<\/script>/gi, " ")
        .replace(/<style[\s\S]*?<\/style>/gi, " ")
        .replace(/<[^>]+>/g, " ")
        .replace(/\s+/g, " ")
        .trim();
    if (!plain) return fallback;
    return `${fallback}：${plain.slice(0, 500)}`;
}
