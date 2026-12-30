// Package pixhost 负责自定义图床的上传请求与返回链接解析。
// 配置由前端 localStorage 保存、随任务传入，服务端不落盘、不记日志（含 key）。

package pixhost

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// ProviderPixhost / ProviderCustom 是图床选择标识；空值按 Pixhost 处理（兼容旧客户端）。
const (
	ProviderPixhost = "pixhost"
	ProviderCustom  = "custom"
)

// Key 传递方式：表单字段 key（Chevereto 等）或 Authorization: Bearer（兰空等）。
const (
	CustomKeyModeForm   = "form"
	CustomKeyModeBearer = "bearer"
)

// CustomHostConfig 表示自定义图床的一次上传配置。
type CustomHostConfig struct {
	APIURL    string
	Key       string
	FileField string // 文件表单字段名，默认 file（Chevereto 为 source，EasyImages 为 image）
	KeyMode   string // form / bearer，默认 form
	KeyField  string // form 模式下 Key 的表单字段名，默认 key（EasyImages 为 token）
	URLPath   string // 返回链接 JSON 路径如 data.url，空则自动探测
}

// NormalizeUploadOptions 校验并规范化图床选择与自定义配置。
func NormalizeUploadOptions(options UploadOptions) (UploadOptions, error) {
	provider := strings.ToLower(strings.TrimSpace(options.Provider))
	switch provider {
	case "", ProviderPixhost:
		options.Provider = ProviderPixhost
		options.Custom = CustomHostConfig{}
		if _, err := NormalizeDomain(options.Domain); err != nil {
			return UploadOptions{}, err
		}
		return options, nil
	case ProviderCustom:
		options.Provider = ProviderCustom
		custom, err := normalizeCustomHostConfig(options.Custom)
		if err != nil {
			return UploadOptions{}, err
		}
		options.Custom = custom
		return options, nil
	default:
		return UploadOptions{}, fmt.Errorf("图床类型不支持: %s", options.Provider)
	}
}

func normalizeCustomHostConfig(config CustomHostConfig) (CustomHostConfig, error) {
	apiURL := strings.TrimSpace(config.APIURL)
	if apiURL == "" {
		return CustomHostConfig{}, errors.New("自定义图床 API 地址不能为空")
	}
	parsed, err := url.Parse(apiURL)
	if err != nil || parsed.Host == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return CustomHostConfig{}, errors.New("自定义图床 API 地址无效（需 http/https 完整地址）")
	}
	config.APIURL = apiURL

	config.FileField = strings.TrimSpace(config.FileField)
	if config.FileField == "" {
		config.FileField = "file"
	}
	if strings.ContainsAny(config.FileField, " \t\r\n\"") {
		return CustomHostConfig{}, errors.New("自定义图床文件字段名无效")
	}

	config.KeyMode = strings.ToLower(strings.TrimSpace(config.KeyMode))
	switch config.KeyMode {
	case "", CustomKeyModeForm:
		config.KeyMode = CustomKeyModeForm
	case CustomKeyModeBearer:
	default:
		return CustomHostConfig{}, fmt.Errorf("自定义图床 Key 传递方式不支持: %s", config.KeyMode)
	}

	config.KeyField = strings.TrimSpace(config.KeyField)
	if config.KeyField == "" {
		config.KeyField = "key"
	}
	if strings.ContainsAny(config.KeyField, " \t\r\n\"") {
		return CustomHostConfig{}, errors.New("自定义图床 Key 字段名无效")
	}

	config.URLPath = strings.Trim(strings.TrimSpace(config.URLPath), ".")
	return config, nil
}

// uploadCustomSingleImage 上传单张图片到自定义图床，返回直链与缩略图（无缩略图时同直链）。
func uploadCustomSingleImage(ctx context.Context, client *http.Client, config CustomHostConfig, imagePath string) (string, string, error) {
	file, err := os.Open(imagePath)
	if err != nil {
		return "", "", err
	}
	defer file.Close()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	part, err := writer.CreateFormFile(config.FileField, filepath.Base(imagePath))
	if err != nil {
		return "", "", err
	}
	if _, err := io.Copy(part, file); err != nil {
		return "", "", err
	}
	if config.Key != "" && config.KeyMode == CustomKeyModeForm {
		if err := writer.WriteField(config.KeyField, config.Key); err != nil {
			return "", "", err
		}
	}
	if err := writer.Close(); err != nil {
		return "", "", err
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodPost, config.APIURL, &body)
	if err != nil {
		return "", "", redactKey(err, config.Key)
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("Content-Type", writer.FormDataContentType())
	if config.Key != "" && config.KeyMode == CustomKeyModeBearer {
		request.Header.Set("Authorization", "Bearer "+config.Key)
	}

	response, err := client.Do(request)
	if err != nil {
		return "", "", redactKey(err, config.Key)
	}
	defer response.Body.Close()

	payloadBytes, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return "", "", err
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", "", fmt.Errorf("自定义图床返回 HTTP %d: %s", response.StatusCode, summarizeBody(payloadBytes, config.Key))
	}
	directURL, thumbnailURL, err := parseCustomHostResponse(payloadBytes, config.URLPath)
	if err != nil {
		return "", "", fmt.Errorf("%s（返回内容: %s）", err.Error(), summarizeBody(payloadBytes, config.Key))
	}
	return directURL, thumbnailURL, nil
}

// 自动探测的常见返回链接路径：Chevereto image.url、兰空 data.links.url、
// EasyImages/通用 url、data.url、data.link 等。
var customURLCandidates = []string{
	"url",
	"data.url",
	"data.links.url",
	"data.link",
	"image.url",
	"image.image.url",
	"data.image.url",
	"link",
	"result.url",
	"data.path",
	"path",
}

var customThumbCandidates = []string{
	"thumb",
	"thumbnail_url",
	"thumb_url",
	"data.thumbnail_url",
	"data.links.thumbnail_url",
	"image.thumb.url",
	"image.thumbnail.url",
	"data.thumb_url",
}

func parseCustomHostResponse(payloadBytes []byte, urlPath string) (string, string, error) {
	trimmed := strings.TrimSpace(string(payloadBytes))
	// 部分图床直接返回纯文本直链。
	if urlPath == "" && (strings.HasPrefix(trimmed, "http://") || strings.HasPrefix(trimmed, "https://")) && !strings.ContainsAny(trimmed, " \t\r\n") {
		direct, err := normalizeHTTPURL(trimmed)
		return direct, direct, err
	}
	var payload any
	if err := json.Unmarshal(payloadBytes, &payload); err != nil {
		return "", "", errors.New("自定义图床返回内容不是 JSON，无法解析链接")
	}

	raw := ""
	if urlPath != "" {
		raw = lookupJSONPath(payload, urlPath)
		if raw == "" {
			return "", "", fmt.Errorf("自定义图床返回中找不到链接字段 %s", urlPath)
		}
	} else {
		for _, candidate := range customURLCandidates {
			if value := lookupJSONPath(payload, candidate); value != "" {
				raw = value
				break
			}
		}
		if raw == "" {
			return "", "", errors.New("自定义图床返回中未找到图片链接，可在配置里填写返回链接 JSON 路径")
		}
	}
	direct, err := normalizeHTTPURL(raw)
	if err != nil {
		return "", "", fmt.Errorf("自定义图床返回的链接无效: %s", raw)
	}
	thumbnail := direct
	for _, candidate := range customThumbCandidates {
		if value := lookupJSONPath(payload, candidate); value != "" {
			if normalized, err := normalizeHTTPURL(value); err == nil {
				thumbnail = normalized
			}
			break
		}
	}
	return direct, thumbnail, nil
}

// lookupJSONPath 按点分路径取值，数字段表示数组下标；非字符串返回空。
func lookupJSONPath(payload any, path string) string {
	current := payload
	for _, segment := range strings.Split(path, ".") {
		switch node := current.(type) {
		case map[string]any:
			next, ok := node[segment]
			if !ok {
				return ""
			}
			current = next
		case []any:
			index, err := strconv.Atoi(segment)
			if err != nil || index < 0 || index >= len(node) {
				return ""
			}
			current = node[index]
		default:
			return ""
		}
	}
	if value, ok := current.(string); ok {
		return strings.TrimSpace(value)
	}
	return ""
}

func summarizeBody(payloadBytes []byte, key string) string {
	text := strings.TrimSpace(string(payloadBytes))
	if key != "" {
		text = strings.ReplaceAll(text, key, "***")
	}
	text = strings.Join(strings.Fields(text), " ")
	const maxLen = 300
	if len(text) > maxLen {
		text = text[:maxLen] + "…"
	}
	if text == "" {
		return "(空响应)"
	}
	return text
}

func redactKey(err error, key string) error {
	if err == nil || key == "" {
		return err
	}
	if strings.Contains(err.Error(), key) {
		return errors.New(strings.ReplaceAll(err.Error(), key, "***"))
	}
	return err
}
