// 自定义图床类型预设：选预设后自动填文件字段名、Key 传递方式与返回链接路径，
// 用户只需填 API 地址和 Key。通用自定义保留全部手动字段。
export const IMAGE_HOST_PRESETS = {
    chevereto: {
        label: "Chevereto（如 freeimage.host）",
        hint: "适用于 Chevereto 系统图床（如 freeimage.host）：只需填 API 地址和 Key，字段名等参数已自动填好。",
        apiPlaceholder: "https://freeimage.host/api/1/upload",
        fileField: "source",
        keyMode: "form",
        keyField: "key",
        urlPath: "image.url",
    },
    lsky: {
        label: "兰空 Lsky",
        hint: "适用于兰空图床（Lsky Pro）：只需填 API 地址和 Token，字段名等参数已自动填好。",
        apiPlaceholder: "https://img.example.com/api/v1/upload",
        fileField: "file",
        keyMode: "bearer",
        keyField: "key",
        urlPath: "data.links.url",
    },
    easyimages: {
        label: "EasyImages",
        hint: "适用于 EasyImages 2.0：只需填 API 地址和 Token（需在图床后台开启 API 上传），字段名等参数已自动填好。",
        apiPlaceholder: "https://img.example.com/api/index.php",
        fileField: "image",
        keyMode: "form",
        keyField: "token",
        urlPath: "url",
    },
    generic: {
        label: "通用自定义",
        hint: "其他图床选这个，手动填写文件字段名、Key 传递方式和返回链接路径（不确定时返回路径可留空自动探测）。",
        apiPlaceholder: "https://img.example.com/api/upload",
        fileField: "file",
        keyMode: "form",
        keyField: "key",
        urlPath: "",
    },
};

export function normalizeImageHostPreset(value) {
    return Object.hasOwn(IMAGE_HOST_PRESETS, value) ? value : "generic";
}

// applyImageHostPreset 把预设参数写入配置，保留用户已填的 API 地址和 Key。
export function applyImageHostPreset(custom, preset) {
    const name = normalizeImageHostPreset(preset);
    const definition = IMAGE_HOST_PRESETS[name];
    return {
        ...custom,
        preset: name,
        fileField: definition.fileField,
        keyMode: definition.keyMode,
        keyField: definition.keyField,
        urlPath: definition.urlPath,
    };
}
