# minfo

本地媒体 Web 工具：MediaInfo / BDInfo、截图、20 格合图、图床链接、制作种子。

![minfo 主界面](docs/images/ui-main.png)

> Fork 自 [mirrorb/minfo](https://github.com/mirrorb/minfo)（MIT）。当前版本 `1.1.8-contact.5`，更新见 [CHANGELOG](CHANGELOG.md)。镜像：`ghcr.io/ss0927/minfo:latest`（amd64 / arm64，推送 `master` 自动测试并构建）。

## 功能

- MediaInfo / BDInfo（精简 / 完整），一键下载 `.nfo`
- 截图 1–10 张，PNG / JPG，ZIP 下载；支持字幕、SAR、HDR / Dolby Vision 色调映射
- **20 格合图**（4×5）：随截图附带，或单独生成；固定输出 JPG
- 图床链接：默认 Pixhost，或自定义图床（Chevereto / 兰空 / EasyImages 预设，只填地址和 Key）
- 结果保留约 1 小时：预览、单张 / 整包下载、查看上次结果；关网页、熄屏不中断任务，重开自动恢复
- 手机 / 平板 / 电脑自适应界面
- 支持普通视频、蓝光 / DVD 目录、ISO 及 ISO 内部路径

![截图预览与合图](docs/images/ui-preview.png)

## 截图与合图

- **场景选帧**：截图前先低分辨率扫描，避开黑场和转场，选帧偏向后段、跳过片头。效果更好，但**比随机截图慢**，4K 长片合图通常需要数分钟。设 `MINFO_SCENE_SELECT=0` 可关回随机选帧。
- **合图固定 JPG**：界面上的 PNG / JPG 只决定单张截图格式，不影响合图。合图每格最高 2560px 宽，超 9MB 自动降档，避免超过图床限制。
- **进度与预计时间**：长任务显示百分比、当前阶段、已用时和预计剩余时间（按实际进度估算）；所有任务都可停止。
- 单独生成合图在后台异步运行，不受反向代理同步超时影响；失败自动降级重试（关字幕、再关 HDR）。

## 部署

```yaml
services:
  minfo:
    image: ghcr.io/ss0927/minfo:latest
    container_name: minfo
    privileged: true
    ports:
      - "28080:28080"
    environment:
      PORT: "28080"
      # 可选：Web 登录（公网部署建议设置）
      # WEB_USERNAME: "admin"
      # WEB_PASSWORD: "改成你的强密码"
    volumes:
      - /lib/modules:/lib/modules:ro
      - /your/media/path:/media:ro
    restart: unless-stopped
```

```bash
docker compose up -d          # 启动
docker compose pull && docker compose up -d   # 更新
```

> 公网访问请设置 `WEB_PASSWORD`，或放在带认证的 HTTPS 反向代理后，不要把未认证端口直接暴露到公网。`privileged: true` 为 ISO 挂载所需，媒体目录建议只读挂载。

## 配置

| 变量 | 说明 |
|---|---|
| `PORT` | 监听端口，默认 `28080` |
| `WEB_USERNAME` / `WEB_PASSWORD` | Web 登录，设置密码后生效 |
| `MEDIA_ROOTS` | 媒体根目录，多个以 `:` 分隔；默认自动探测挂载点。所有路径限制在根目录内 |
| `MINFO_SCENE_SELECT` | `0` 关闭场景选帧，回退随机截图 |
| `MINFO_CONTACT_WORKERS` | 合图并行截帧数 1–4，默认 2 |
| `REQUEST_TIMEOUT` | 单次请求超时，默认 `20m` |

## 说明

- 任务和结果只保存在服务内存与临时目录，保留约 1 小时；服务重启后不恢复，不是长期存档。
- 自定义图床配置保存在浏览器本地，Key 只随任务传给后端，服务端不存储、不记日志。
- 版本号规则：`上游版本-contact.小版本`，每批 Fork 改动小版本 +1。

## 许可证

[MIT License](LICENSE)，原项目版权归 mirrorb 所有。
