<div align="center">

# minfo

**本地媒体，一键出图。**

MediaInfo · BDInfo · 截图 · 合图 · 图床链接 · 制作种子

[![Version](https://img.shields.io/badge/version-1.1.8--contact.6-4c8bf5)](CHANGELOG.md)
[![Docker](https://img.shields.io/badge/ghcr.io-ss0927%2Fminfo-2496ed?logo=docker&logoColor=white)](https://github.com/ss0927/minfo/pkgs/container/minfo)
[![Arch](https://img.shields.io/badge/amd64%20%7C%20arm64-555)](#部署)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)

![minfo 主界面](docs/images/ui-main.png)

</div>

> Fork 自 [mirrorb/minfo](https://github.com/mirrorb/minfo)。推送 `master` 自动测试并构建双架构镜像，不发 Release。

## 功能

| | |
|---|---|
| **信息** | MediaInfo / BDInfo（精简 / 完整），一键下载 `.nfo` |
| **截图** | 1–10 张，PNG / JPG，ZIP 下载；字幕、SAR、HDR / Dolby Vision 色调映射 |
| **合图** | 12 / 16 / 20 / 24 / 32 格可选，随截图附带或单独生成，固定输出 JPG，格间留白、带时间戳 |
| **图床** | 默认 Pixhost；自定义图床预设 Chevereto / 兰空 / EasyImages，只填地址和 Key |
| **队列** | 多个任务排队串行执行，结果列表按文件查看，不串结果 |
| **保留** | 结果保留约 1 小时，预览与查看上次结果；关网页、熄屏不中断，重开自动恢复 |
| **界面** | 手机 / 平板 / 电脑自适应 |
| **媒体** | 普通视频、蓝光 / DVD 目录、ISO 及 ISO 内部路径 |

<div align="center">

![截图预览与合图](docs/images/ui-preview.png)

</div>

## 截图与合图

- **场景选帧** — 先低分辨率扫描，避开黑场与转场，偏向后段、跳过片头，并带随机偏移，同一视频每次选帧不同。效果更好，但**比随机截图慢**，4K 长片合图通常需要数分钟。`MINFO_SCENE_SELECT=0` 可关闭。
- **任务队列** — 截图、合图、图床链接可连续提交排队，串行执行；只有一个任务时直接显示结果，多个时在列表中点开各自结果。
- **合图固定 JPG** — 界面上的 PNG / JPG 只决定单张截图。每格最高 2560px，超 9MB 自动降档。
- **进度可见** — 百分比、当前阶段、已用时（按提交时间计，刷新不归零）、预计剩余时间；排队可取消，运行中可停止。
- **后台生成** — 单独合图异步运行，不受代理超时影响；失败自动降级重试。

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
      # WEB_USERNAME: "admin"          # 可选：Web 登录
      # WEB_PASSWORD: "改成你的强密码"  # 公网部署建议设置
    volumes:
      - /lib/modules:/lib/modules:ro
      - /your/media/path:/media:ro
    restart: unless-stopped
```

```bash
docker compose up -d                        # 启动
docker compose pull && docker compose up -d # 更新
```

> 公网访问请设置 `WEB_PASSWORD`，或放在带认证的 HTTPS 反向代理后。`privileged: true` 为 ISO 挂载所需，媒体目录建议只读。

## 配置

| 变量 | 说明 |
|---|---|
| `PORT` | 监听端口，默认 `28080` |
| `WEB_USERNAME` / `WEB_PASSWORD` | Web 登录，设置密码后生效 |
| `MEDIA_ROOTS` | 媒体根目录，多个以 `:` 分隔；默认自动探测，所有路径限制在根内 |
| `MINFO_SCENE_SELECT` | `0` 关闭场景选帧 |
| `MINFO_CONTACT_WORKERS` | 合图并行截帧 1–4，默认 2 |
| `REQUEST_TIMEOUT` | 单次请求超时，默认 `20m` |

## 说明

- 任务与结果只保存在内存和临时目录，保留约 1 小时，重启不恢复。
- 自定义图床配置存浏览器本地，Key 不在服务端存储或记日志。
- 版本号：`上游版本-contact.小版本`，每批 Fork 改动 +1。详见 [CHANGELOG](CHANGELOG.md)。

<div align="center">

[MIT License](LICENSE) · 原项目版权归 mirrorb 所有

</div>
