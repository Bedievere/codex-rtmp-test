# Switch Demo 需求文档

## 1. 背景与目标
本项目用于直播信源切换、信源复用与断流自恢复的测试验证。
目标是提供一套可视化 Web 界面和标准 API，支持多路信源切换、单信源复用输出、断流自恢复与自动回切，并通过 SRS 的 WebRTC 预览实现低延迟观察。

## 2. 范围
### 2.1 覆盖范围
- 直播信源多路切换（手动切换 + 自动故障切换 + 自动回切）。
- 直播信源复用（单源多输出复用，使用 FIFO + FFmpeg tee）。
- 断流自恢复（基于 ffprobe 探测 + 指数退避重试）。
- Web 控制台（React + shadcn/ui）用于创建会话、切换信源、查看状态与预览。

### 2.2 不在范围
- 长期持久化存储（当前仅内存状态）。
- 用户鉴权与权限系统。
- 复杂编排和多租户能力。
- 完整的生产监控与告警系统。

## 3. 核心业务概念
- 会话（Session）：一次测试任务，包含多个信源与多个输出。
- 信源（Source）：RTMP 输入地址，按优先级排序。
- 输出（Output）：推送到 SRS 的 RTMP 输出，供 WebRTC 预览。
- Hub：每个信源对应一个 FFmpeg 进程，单次拉流，多路 FIFO 输出。
- Switcher：每个输出对应一个 FFmpeg 进程，从多个 FIFO 读取并通过 streamselect 选择。

## 4. 功能需求
### 4.1 会话管理
- 创建会话时必须提供信源与输出。
- 会话创建后自动启动所有 Hub 与 Switcher 进程。
- 支持列出会话、查询会话详情、删除会话。

### 4.2 信源切换
- 支持对每个输出进行手动切换到指定信源。
- 使用 FFmpeg `streamselect` / `astreamselect` 动态切换，ZMQ 控制，不重启进程。

### 4.3 信源复用
- 单个信源仅拉流一次。
- Hub 使用 `tee` 将流写入多个 FIFO。
- Switcher 从多个 FIFO 读取并选择其中一路输出。

### 4.4 断流自恢复
- 使用 `ffprobe` 定期探测信源是否可用。
- 当连续失败达到阈值时标记为 `down`，并触发自动切换。
- 进入 `recovering` 状态后按重试计划进行恢复检查。
- 当恢复成功时标记为 `up` 并执行自动回切。
- 当超过最大恢复时间仍失败，标记为 `failed` 并保持 fallback 输出。

### 4.5 状态与事件
- 状态包含：`up`、`down`、`recovering`、`failed`、`disabled`。
- WebSocket 推送事件，包含信源状态变化、输出切换事件、会话创建删除等。

### 4.6 Web UI
- 创建会话：输入会话名、信源列表（name、inputUrl、streamName、priority）、输出列表。
- 输出卡片：显示输出状态、当前信源、RTMP 地址、WebRTC 预览。
- 信源卡片：显示状态、输入地址、优先级、WebRTC 预览，支持手动标记 up/down。
- 需要实时更新（通过 WebSocket 或轮询）。

## 5. 技术方案要求
### 5.1 FFmpeg 方案
- 切换：`streamselect` / `astreamselect` + `zmq` / `azmq`。
- 复用：Hub 使用 `tee` 输出到多 FIFO。
- Switcher 读取多 FIFO 并输出到 SRS RTMP。

### 5.2 SRS WebRTC 预览
- 预览使用 WHEP，URL 由 `SRS_WHEP_BASE + ?app=<app>&stream=<stream>` 拼接。
- 输出流对应 `rtmp://<SRS_RTMP_URL>/<stream>`。

### 5.3 ZMQ
- 每个输出分配两个端口（video/audio）。
- 发送 `streamselect@vs map N` 与 `astreamselect@as map N` 控制切换。

## 6. API 需求
### 6.1 REST API
- `POST /api/v1/switch-tests` 创建会话。
- `GET /api/v1/switch-tests` 列表。
- `GET /api/v1/switch-tests/{id}` 详情。
- `DELETE /api/v1/switch-tests/{id}` 删除。
- `POST /api/v1/switch-tests/{id}/switch` 手动切换输出。
- `POST /api/v1/switch-tests/{id}/sources/{sourceId}/status` 手动更新信源状态。

### 6.2 WebSocket
- `GET /ws/switch-tests` 事件流。
- 事件类型至少包含：`session.created`、`session.deleted`、`source.status`、`output.switched`。

## 7. 非功能需求
- 低延迟：输出使用 `-tune zerolatency` 和固定 GOP。
- 可观测性：输出/信源日志写入 RUN_DIR。
- 可配置性：通过 `.env` 配置 FFmpeg/SRS/端口/探测参数。
- 可靠性：异常退出可通过重启会话/进程恢复。

## 8. 运行与配置要求
### 8.1 必要依赖
- FFmpeg（需启用 `libzmq`）
- ffprobe
- SRS（RTMP + WHEP）

### 8.2 环境变量
- `FFMPEG_BIN`
- `FFPROBE_BIN`
- `SRS_RTMP_URL`
- `SRS_WHEP_BASE`
- `SRS_APP`
- `FIFO_DIR`
- `RUN_DIR`
- `ZMQ_BASE_PORT`
- `PROBE_INTERVAL`
- `PROBE_FAILS`
- `PROBE_SUCCESSES`

## 9. 验收标准
- 能创建包含多信源和多输出的会话。
- 能对指定输出切换信源，输出持续稳定。
- 当主信源不可用时自动切换到备用源。
- 当主信源恢复时自动回切到优先级最高的信源。
- Web UI 能实时显示状态并提供预览。
