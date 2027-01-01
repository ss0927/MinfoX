<div align="center">

# MinfoX

面向自托管媒体库的 Web 工具：一键生成 MediaInfo / BDInfo、截图、合图和图床链接。

[![Version](https://img.shields.io/badge/version-1.1.8--contact.6-4c8bf5)](CHANGELOG.md)
[![Docker](https://img.shields.io/badge/ghcr.io-ss0927%2Fminfox-2496ed?logo=docker&logoColor=white)](https://github.com/ss0927/MinfoX/pkgs/container/minfox)
[![Arch](https://img.shields.io/badge/amd64%20%7C%20arm64-555)](#快速部署)
[![License](https://img.shields.io/badge/license-MIT-green)](LICENSE)

![MinfoX 主界面（电脑端）](docs/images/minfox-desktop.png)

</div>

## 功能概览

| 类别 | 功能 |
|---|---|
| 媒体信息 | MediaInfo / BDInfo（精简 / 完整），一键下载 `.nfo`；支持普通视频、蓝光 / DVD 目录、ISO 及 ISO 内部路径 |
| 智能截图 | 1–10 张，PNG / JPG，ZIP 下载；场景选帧；字幕、SAR、HDR / Dolby Vision 色调映射 |
| 截图合成 | 12 / 16 / 20 / 24 / 32 格合图，可随截图附带或单独生成；格间留白、带时间戳，固定输出 JPG |
| 图床上传 | 默认 Pixhost；自定义图床预设 Chevereto、兰空 Lsky、EasyImages，只填 API 地址和 Key |
| 批量任务 | 多个任务排队串行执行，结果按文件独立查看；进度、预计剩余时间、取消与停止 |
| 界面 | 手机 / 平板 / 电脑自适应；结果预览与上次结果恢复 |

另支持制作种子。

## 核心功能

### 场景选帧

截图和合图默认使用场景选帧，而不是完全随机截取：

- 先以低分辨率扫描每段中心附近的窗口，正式截图仍为原始分辨率；
- 避开黑场，选帧点落在场景切换之后，尽量避开转场帧；
- 选帧分布偏向影片后段，并跳过片头区域；
- 每段带随机偏移，同一视频每次生成的选帧不同；
- 扫描失败时自动回退到随机时间点，不中断任务。

场景选帧效果更好，但**比随机截图慢**，4K 长片生成合图通常需要数分钟。如需关闭，设置环境变量 `MINFO_SCENE_SELECT=0`。

### 合图

- 格数可选 12 / 16 / 20 / 24 / 32，默认 20 格；
- 格子之间留白，每格右下角带时间戳；
- 合图固定输出 JPG，界面上的 PNG / JPG 选项只决定单张截图格式；
- 每格最高 2560px 宽，整图超过约 9MB 时自动降档压缩；
- 单独生成合图在后台异步运行，不受反向代理请求超时影响；失败时自动降级重试（依次关闭字幕、关闭 HDR）。

### 批量任务队列

- 截图、合图、图床链接等任务可以连续提交，排队串行执行，同一时间只跑一个；
- 只有一个任务时结果直接显示；多个任务时在队列列表中点开各自结果，不会串结果；
- 显示百分比、当前阶段、已用时和预计剩余时间（按实际进度速率估算）；
- 排队中的任务可以取消，运行中的任务可以停止。

### 图床预设

- 默认使用 Pixhost，无需配置；
- 自定义图床提供 Chevereto（如 freeimage.host）、兰空 Lsky、EasyImages 三种预设，只需填写 API 地址和 Key / Token，字段名等参数自动填好；也支持手动填写的通用模式；
- 自定义图床配置保存在浏览器本地，Key 随任务传入，服务端不落盘、不记日志。

## 界面预览

电脑端（1440 × 900）：

![MinfoX 电脑端](docs/images/minfox-desktop.png)

平板端（768 × 1024）：

![MinfoX 平板端](docs/images/minfox-tablet.png)

手机端（390 × 844）：

![MinfoX 手机端](docs/images/minfox-mobile.png)

## 功能截图

![MediaInfo 结果](docs/images/ui-mediainfo.png)

*MediaInfo / BDInfo 结果，可下载 `.nfo`。*

![截图预览与合图](docs/images/ui-preview.png)

*截图预览与合图，预览使用缩小图，点击查看原图。*

## 快速部署

使用 Docker Compose：

```yaml
services:
  minfox:
    image: ghcr.io/ss0927/minfox:latest
    container_name: minfox
    privileged: true
    ports:
      - "28080:28080"
    environment:
      PORT: "28080"
      # WEB_USERNAME: "admin"          # 可选：Web 登录用户名
      # WEB_PASSWORD: "change-me"      # 可选：设置后启用登录认证
    volumes:
      - /lib/modules:/lib/modules:ro
      - /your/media/path:/media:ro
    restart: unless-stopped
```

```bash
docker compose up -d                        # 启动
docker compose pull && docker compose up -d # 更新
```

启动后访问 `http://<服务器地址>:28080`。

说明：

- `/your/media/path` 换成自己的媒体目录，建议只读挂载（`:ro`）。可以挂载多个目录，程序会自动探测挂载点作为媒体根目录，也可用 `MEDIA_ROOTS` 显式指定（见配置说明）。
- `privileged: true` 和 `/lib/modules` 挂载是挂载 ISO 镜像所需的：程序需要在容器内挂载 ISO 并可能加载 `udf` 内核模块。如果不处理 ISO，可以移除这两项，其余功能不受影响。
- 公网部署请设置 `WEB_PASSWORD` 启用登录认证，或放在带认证的 HTTPS 反向代理之后，不要裸奔在公网。

## 配置说明

| 环境变量 | 默认值 | 说明 |
|---|---|---|
| `PORT` | `28080` | 服务监听端口 |
| `WEB_USERNAME` | 空 | Web 登录用户名；仅设置密码时可不填 |
| `WEB_PASSWORD` | 空 | Web 登录密码；设置后启用 Basic Auth，未设置则无认证 |
| `MEDIA_ROOTS` | 自动探测 | 媒体根目录，多个以 `:` 分隔；所有输入路径都限制在根目录内。未设置时自动探测挂载点，探测不到则使用 `/media` |
| `MINFO_SCENE_SELECT` | 启用 | 设为 `0` 关闭场景选帧，回退随机截取 |
| `MINFO_CONTACT_WORKERS` | `2` | 合图并行截帧数，范围 1–4；格数少于 8 时自动单路 |
| `REQUEST_TIMEOUT` | `20m` | 单次请求超时，格式如 `20m`、`1h`；非法值回退默认值 |
| `BDINFO_ARGS` | 空 | 传给 BDInfoCLI 的额外参数，一般无需设置 |

## 常见问题

### ISO 打不开或挂载失败

ISO 需要容器具备挂载权限：确认 Compose 中保留了 `privileged: true` 和 `/lib/modules:/lib/modules:ro`。在不支持特权容器的环境（如部分 NAS、受限的云容器）中，ISO 功能可能无法使用，普通视频文件不受影响。

### 媒体目录看不到文件或无权限

- 确认媒体目录已正确挂载进容器，且容器内用户对该目录有读权限；
- 路径必须位于媒体根目录内：自动探测不准时，用 `MEDIA_ROOTS` 显式指定容器内路径，多个目录以 `:` 分隔。

### 关闭网页后任务还继续吗

任务在服务端后台运行，关闭网页、熄屏不影响执行。不同情况的区别如下：

| 情况 | 任务 | 结果 |
|---|---|---|
| 关闭浏览器 / 网页 | 继续运行 | 重新打开页面可恢复查看进度和结果 |
| 刷新或重新打开页面 | 继续运行 | 自动恢复进度；已完成的结果可通过「查看上次结果」打开 |
| Docker 容器或服务进程重启 | 中断，不恢复 | 不保留，需要重新生成 |
| 结果超过保留时间 | — | 自动清理，约保留 1 小时，过期后需重新生成 |

任务状态只保存在内存中，结果文件保存在服务端临时目录，均不做持久化。批量队列的条目保存在浏览器本地，刷新后排队任务会继续，但服务重启后队列中的任务同样无法恢复结果。

### 图床配置和密钥存在哪里

自定义图床的 API 地址和 Key 保存在浏览器本地（localStorage），生成链接时随任务传给服务端使用，服务端不落盘、不写入日志。换浏览器或清除浏览器数据后需要重新填写。

## 项目来源与许可证

MinfoX 基于 [mirrorb/minfo](https://github.com/mirrorb/minfo) 修改，是独立修改和持续开发的版本，并非原作者的官方版本。旧镜像 `ghcr.io/ss0927/minfo` 不再更新，新部署请使用 `ghcr.io/ss0927/minfox`；原有端口、挂载路径和 `MINFO_` 开头的环境变量保持不变。在原项目基础上主要增加了：

- 场景选帧（低分辨率扫描、避开黑场与转场、后段权重、随机偏移）；
- 合图格数档位、格间留白与时间戳、后台生成与失败降级重试；
- 批量任务队列、进度与预计剩余时间、结果预览与恢复；
- 自定义图床预设（Chevereto / 兰空 Lsky / EasyImages）；
- 响应式界面。

版本号规则为 `上游版本-contact.小版本`，变更记录见 [CHANGELOG](CHANGELOG.md)。推送 `master` 会自动测试并构建 amd64 / arm64 双架构 Docker 镜像，不发布 Release。

本项目使用 [MIT License](LICENSE)，原项目版权归 mirrorb 所有。
