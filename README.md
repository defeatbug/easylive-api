# easylive-api（服务端）

轻量级 WebRTC 实时音视频会议系统 —— 媒体面（SFU）+ 信令 + 业务接口，**单进程**部署。

| 领域 | 选型 |
|---|---|
| 媒体面 | Go + Pion WebRTC v4（单端口 UDP mux、RTP 只转发不转码不混流） |
| HTTP / 信令 | Fiber v2 + `gofiber/contrib/websocket` |
| 业务接口 | REST（Fiber：会议 / 账号 / 管理 / 录制 / 指标）+ GraphQL（gqlgen，运维与评测用，非开发环境需 `X-API-Key`） |
| 数据 | PostgreSQL；业务实体用 **Ent**、指标时序用 **sqlc**（共用同一个 pgxpool）；**不引入 Redis**：会话与媒体状态驻留进程内存 |
| 会议智能 | 本地 whisper.cpp 转写 → DeepSeek 生成纪要；`@AI` 提问 → DeepSeek → Piper TTS → **虚拟参会者**语音轨（见 [docs/ai-setup.md](docs/ai-setup.md)） |
| 开发环境 | Dev Container |

## 部署

单节点生产部署（宿主机二进制 + systemd + nginx）见 **[deployment-example/README.md](deployment-example/README.md)**。

内网 SFU 对公网提供会议时，参阅[中继配置与跨网验收](deployment-example/api/README.md#内网-sfu-与公网参会)。浏览器使用临时 TURN 凭证。固定的 `EXTERNAL_TURN_*` 口令仅供 SFU 使用。

## 快速开始

### 方式 A：Dev Container（推荐）

```bash
cp .env.example .env          # compose 的 env_file 必需；缺失会直接报错
# VS Code：命令面板 → Dev Containers: Reopen in Container
go run .                      # 容器内
```

### 方式 B：宿主机直接跑

```bash
cp .env.example .env
docker compose up -d          # 只起 postgres（媒体面不需要它）
go run .                      # 监听 :8080，媒体 UDP :7881
```

> `docker compose` 只在宿主机可用；devcontainer 内默认没有 docker CLI（容器内用 `make run/gen/test`）。

### 验证

```bash
curl localhost:8080/healthz   # 房间/参与者/轨道/WS 连接数/goroutine/内存
go test ./signaling/ -v -timeout 180s
```

## 目录与职责

```
main.go                 装配顺序：配置 → 数据库(可选) → Pion 引擎 → 房间管理器 → 信令 Hub → Fiber → 优雅关闭
build.sh                部署构建：交叉编译 linux/amd64 静态二进制到 build/bin/
fetch-ai-assets.sh      下载 AI 语音产物（Piper amd64 + 语音模型 + Whisper 模型）到 build/ai/
config/                 环境变量读取（含默认值）与关键配置打印
protocol/               信令协议的**唯一事实源**（Go 侧），与 web/src/lib/protocol.ts 1:1 对齐
sfu/
  engine.go             Pion SettingEngine：单端口 UDP mux、对外地址广播(SetNAT1To1IPs)、STUN/TURN、默认拦截器
  room.go               Manager（房间表）+ Room（参与者/轨道/订阅矩阵、广播、状态快照）
  participant.go        两条 PeerConnection（pub/sub）、发布与订阅、ICE 候选、重协商
  track.go              PublishedTrack：RTP 转发热路径、关键帧请求(PLI)、RTCP 排空
signaling/
  hub.go                会话注册表、连接数上限
  client.go             单连接的读写泵（唯一写协程）、心跳、请求响应回带 id
  handler.go            /ws 路由 + 协议分发（请求→响应，状态变更→事件）
  e2e_test.go           端到端冒烟测试（不需要浏览器）
ai/                    AI 会议总结 + 问答助手：转写后端可插拔（本地 whisper.cpp / OpenAI）、DeepSeek 纪要、
                       Piper TTS、AI 虚拟参会者的音频轨
auth/                  JWT 签发与校验、argon2id 口令、HttpOnly 会话 Cookie、头像存储
mediarec/              会议录制：RTP 旁路写 IVF/Ogg、有界队列与丢帧计数、manifest 原子写入
recorder/              指标采样协程：房间快照 → Ent(rooms/meetings) + sqlc(metric_samples)
turn/                  coturn 临时凭证（HMAC）签发
sysinfo/               进程 CPU 时间采样（getrusage，供 /healthz 的 cpuSeconds 差分算占用率）
server/                Fiber 装配与 REST 路由：server.go 负责中间件与挂载，其余按域拆分
                       （rooms.go / auth_routes.go / auth_profile.go / admin.go / recordings.go / metricsview.go）
HTTP 路由              /healthz、/ws、/token、/ice、/graphql（开发环境另有 /playground）、
                       /rooms、/auth/*、/admin/*、/recordings、/metrics/*
store/                 数据访问层：Ent（业务实体）+ sqlc（指标聚合）共用同一个 pgxpool
store/queries/         sqlc 的查询定义（指标时序的写入与聚合）
store/sqlcgen/         sqlc 生成代码（勿手改）
ent/schema/            Ent 实体定义（rooms / meetings），`go generate ./ent` 生成 ent/
graph/                 gqlgen：schema.graphqls + resolver + 生成代码
deployment-example/    生产部署（二进制 + systemd + nginx + .env 模板，见 deployment-example/README.md）
loadtest/              合成压测客户端（只收发 RTP，不编码/解码）
cmd/loadtest/          压测入口（CLI：路数/码率/时长 → CSV + P50/P95 汇总）
cmd/dbcheck/           连库自检：Ent 与 sqlc 各跑一遍读写并逐项打印（`make db-check`）
cmd/rtpfix/            离线修包工具（分析录制缺陷时用）
docs/                  evaluation.md（评测口径）、auth-api.md（账号接口）、feature-flags.md（界面开关）、ai-setup.md（AI 配置）
scripts/matrix.sh      实验矩阵 runner
migrations/            单一 DDL 事实源（001_init.sql 起，启动时按序自动执行）
```

## 评测工具链（M6）

四个维度都有明确的测量口径，细节见 **[docs/evaluation.md](docs/evaluation.md)**：

```bash
go run ./cmd/loadtest -ws ws://127.0.0.1:8080/ws -room bench \
  -lanes 4 -duration 30s -video-kbps 800 -audio-kbps 64 -subscribe
# 输出：results/<时间戳>-<tag>/{lanes.csv,server.csv,summary.json,summary.md}
```

- **为什么用合成客户端**：浏览器压测会被测试机的编解码/渲染能力先卡住，测出来的是"测试机的上限"；
  合成客户端只收发 RTP，测的是**服务端的转发与信令开销**。主观画质必须另用真实浏览器测。
- **单向延迟**用合成视频 RTP 载荷携带发送时刻（同一进程时钟），得到"传输 + 服务端转发"的耗时，
  **不含**采集/编码/解码/渲染——这个边界必须写清楚，否则数字会被误读。
- **CPU** 用 `/healthz` 的 `cpuSeconds`（`getrusage` 累计值）差分算；`/healthz` 里不自己算百分比，
  是为了让采样方掌握采样窗口。
- 两个踩过的坑（都写进文档了）：RTT 必须取**被提名**的候选对（取所有 succeeded 对的最大值会虚高约 500 倍）；
  单向延迟的两端必须共用**同一个时钟原点**（各用各的启动时刻会算出负数）。

## 数据层：Ent + sqlc 的混合方案

数据库**不在媒体热路径上**（会话、轨道、订阅全在进程内存里，ADR D8），它只承担两类负载，
而这两类负载的形状完全不同，所以刻意分成两套访问层：

| 谁 | 管什么 | 为什么 |
|---|---|---|
| **Ent** | `rooms` / `meetings`（业务实体、1-N 关系、写入） | 有实体关系与业务规则（upsert 幂等、关闭房间要级联收尾会议），需要 schema 即代码 |
| **sqlc** | `metric_samples`（指标时序：高写入 + 强聚合） | 查询是"按时间桶 GROUP BY、取均值/峰值"，显式 SQL 最直接；也避免 ORM 的懒加载意外发生在采样协程里 |

三条硬约束：

1. **一张表只有一个写者**。`rooms`/`meetings` 只由 Ent 写，`metric_samples` 只由 sqlc 写。
2. **共用一个 pgxpool**。Ent 通过 `stdlib.OpenDBFromPool(pool)` 拿到 `database/sql` 视图，
   sqlc 直接用同一个 pool —— 连接数不会翻倍，也不会出现"两个池各占一半"的坑。
3. **单一 DDL 事实源**：`migrations/*.sql`。sqlc 直接读它生成类型；Ent schema 与它的一致性
   由 `store/schema_drift_test.go` 双向校验（Ent 有列而迁移没有、或迁移有列而 Ent 没有，
   都会让 `go test` 失败 —— 这个守卫做过反证，确认它真的会红）。

代码生成（两者都在本地跑，不需要数据库）：

```bash
go generate ./ent     # 按 ent/schema 生成 ent/（--feature sql/upsert）
sqlc generate         # 按 migrations/ + store/queries 生成 store/sqlcgen/
```

> 有可用 Postgres 的机器上，更推荐用 `atlas migrate diff` 从 Ent schema 反推迁移，
> 那样连"迁移与 schema 对齐"这件事都不需要人盯。本仓库当前是手写迁移 + 漂移测试兜底。

**GraphQL 接口**（`gqlgen`，替换了原先的 501 占位）：

```graphql
# 开发环境还提供 /playground 调试页
{ rooms(limit: 5) { id title createdAt meetingStats { meetings peakTracks } } }
{ roomMetrics(roomId: "demo-room", sinceMinutes: 60) { avgParticipants peakTracks avgRttMs totalBytes } }
mutation { createRoom(id: "demo-room", title: "答辩演示", createdBy: "defender") { id createdAt } }
```

设计取舍：**手写 schema + 手写 resolver，没用 entgql 自动生成**。理由是当前只有
4 个查询 + 3 个变更，手写更可读、生成物更小；entgql 的价值（自动分页/过滤/N+1 处理）
要等实体数量和查询复杂度上来才显现。这是明确的取舍，不是不知道有 entgql。

**运行时怎么写入的**（`recorder` 包）：采样协程每 `METRICS_INTERVAL`（默认 5s）
读一次内存里的房间快照（**不调用 `GetStats()`**，避免干扰转发），然后：

- Ent 路径：`rooms` upsert；首个参与者进房时开始一条 `meetings` 记录，
  房间消失超过宽限期后收尾并写入**峰值人数/峰值轨道数**；进程退出前把进行中的记录全部收尾。
- sqlc 路径：把人数/轨道/包数/字节数写入 `metric_samples`，并按 `METRICS_RETENTION` 清理过期样本。

写库失败只记日志（带限流）、下个周期继续重试，**绝不会影响媒体转发**——这是 ADR D8
"数据库不在媒体热路径上"的具体落实。采样逻辑用内存假实现做了单元测试（4 个用例覆盖峰值统计、
空置宽限、失败后自愈、退出收尾），不需要数据库。

迁移由服务启动时自动执行（`AUTO_MIGRATE=true`，幂等 + advisory lock 防并发），
所以全新部署不需要手动 `psql -f migrations/*.sql`。

### 怎么确认这套东西真的在跑

数据层在"数据库连不上"时会被**整体跳过**（媒体优先的设计），而且故意不写进 go.mod——
这三点加起来很容易让人以为"根本没接 Ent/sqlc"，所以这里给出可直接执行的确认方式：

| 想确认什么 | 命令 / 检查 | 期望看到 |
|---|---|---|
| 生成代码与 SQL 定义是否一致 | `make gen-sqlc` | 无 diff（`store/sqlcgen/` 与 `store/queries/` + `migrations/` 同步） |
| **两层是否真的读写成功** | `make db-check` | Ent 与 sqlc 的写入、聚合、时间桶逐项打印 ✅ |
| 运行中的服务有没有接上库 | `curl -s localhost:8080/healthz` | `"dataLayer":"ok"`、`"metricsSampling":true` |
| 业务接口是否读得到真实数据 | `curl -s -X POST localhost:8080/graphql -H 'Content-Type: application/json' -d '{"query":"{ rooms(limit:3){ id meetingStats{ meetings peakTracks } } }"}'` | 数据库里的真实行 |

**两点容易误解的地方**：

1. **`go.mod` 里搜不到 sqlc 是正常的**。sqlc 是**代码生成器**（CLI），不是运行时依赖；
   它生成的 `store/sqlcgen/` 是提交进仓库的，所以部署机上不需要装 sqlc。
   运行时真正用到的是 `pgx`（`entgo.io/ent` 出现在 go.mod 是因为 Ent 是运行时库）。
2. **宿主机上 `POSTGRES_HOST=postgresql` 一定连不上**：那是 docker compose 内部的服务名。
   宿主机请用 `POSTGRES_HOST=127.0.0.1`，或直接设 `DATABASE_URL`。
   连不上时启动日志会专门提示这一点（`store`/`config` 里的 `ComposeHostHint`）。

线上真实数据长这样（部署后实测，可直接写进论文的实验章节）：

```json
{ "rooms": [ { "id": "demo-room", "meetingStats": { "meetings": 7, "peakParticipants": 5, "peakTracks": 5, "totalDurationSec": 8134 } } ] }
{ "roomMetrics": { "sampleCount": 1628, "avgParticipants": 1.36, "peakTracks": 5, "totalBytes": 8620166647 } }
```

**质量四列的数据来源（客户端上报，不是服务端测的）**：`rtt_ms` / `loss_rate` / `in_kbps` / `out_kbps`
在物理上只能由**端侧**测量——服务端只转发、不解码媒体，测不到"自己到某个浏览器"的 RTT 与丢包。
所以浏览器每 10s 通过信令上报一条 `client_metrics`（`{quality:{rttMs, lossRate, outKbps, inKbps}}`）：

- 协议里 `lossRate` 是**百分比 0–100**；落库前服务端统一除以 100，`metric_samples.loss_rate` 是**比例 0–1**
  （前端图表展示时再乘回 100）。单位只在这一个入口转换一次。
- 服务端做范围校验 + 每参与者 1s 限频 + 30s 过期；采样器只对**未过期样本取平均**写库。
- 没有人在会（或客户端刚进会还没产出 getStats）时这几列就是 0——历史曲线会断开，
  这是"如实反映没有数据"，而不是伪造一条健康平线。
- 压测链路（`cmd/loadtest`）也可以复用同一条消息上报，把合成客户端的 RTT/丢包写进同一张表。

实现位置：`protocol.ClientQuality` → `signaling.handleClientMetrics` → `sfu.Room.SetClientQuality`
→ `recorder` 采样器 → `metric_samples`。口径说明见 `docs/evaluation.md`。

**连库集成测试**（默认跳过，因为"没有数据库"是合法开发状态）：

```bash
DATABASE_URL='postgres://postgres:postgres@127.0.0.1:5432/sfu_dev?sslmode=disable' \
  go test ./store/ -run Integration -v
```

会先执行 `migrations/*.sql`（幂等），再走完房间 upsert → 会议记录生命周期 →
指标写入/窗口聚合/时间桶/清理 的完整链路。

## 信令协议速览

请求（客户端 → 服务端）：`join`、`leave`、`publish`、`answer`、`candidate`、`subscribe`、`unsubscribe`、`unpublish`、`mute`、`chat`、`flash`、`hand_state`、`whiteboard`、`record`、`client_metrics`、`ping`、`moderate`
响应 / 事件（服务端 → 客户端）：`joined`、`publish_answer`、`subscribe_offer`、`participant_joined`、`participant_left`、`participant_state`、`track_published`、`track_unpublished`、`track_muted`、`active_speakers`、`hand_state`、`chat_message`、`flash_message`、`force_mute`、`recording_state`、`whiteboard_op`、`pong`、`error`

约定：
- 消息是**扁平结构**，按 `type` 取字段；`id` 是幂等键，响应原样带回（客户端据此匹配）。
- `sessionId ≠ participantId`：前者绑定连接，后者绑定会议身份（为断线重连预留）。
- `publish` 可重复发送 —— 第二次即**重协商**（开始/停止屏幕共享走这条路）。
- `subscribe` 是**幂等**的：同一条轨道重复订阅时，服务端返回 `sdp` 为空的 `subscribe_offer`
  （表示"已订阅，无需再协商"），不会重复 `AddTrack` 或多出一条 m-line。
- `client_metrics` 是**单向、无响应**的观测上报（浏览器每 10s 一条，见下文"质量四列"）：
  非法值/未入会/过于频繁的上报会被静默丢弃，不会给客户端回 `error`。
- **断线重连（M4）**：`joined` 会下发 `resumeToken`。信令连接意外断开时服务端**不立即视为离会**，
  而是把参与者标记为 `reconnecting`（广播 `participant_state`）并保留轨道与订阅，
  宽限期（`RESUME_GRACE`，默认 30s）内带 `resumeToken` 重连即可恢复**同一个 participantId**。
  两种恢复路径：
  - 媒体面还活着 → 只重建信令绑定（客户端对发布连接做 ICE restart，**SSRC 不变**，服务端不会重复建轨）；
  - 媒体面已死（网络切换/进程挂起）→ 客户端在 `join` 里置 `resetMedia=true`，
    服务端清掉旧轨道并广播 `track_unpublished`（**身份保留**），客户端用同一身份重新发布。
  主动 `leave` 不走宽限期，立即清理并作废令牌。令牌一次性，用过即失效。
- **活跃说话人**：服务端注册 RFC 6464 音频电平头扩展（`sdp.AudioLevelURI`），在转发热路径上
  解析每个音频包的 `-dBov` 值并做指数平滑，**不解码音频**；房间每 300ms 采样一次，
  **只在说话人集合变化时**广播 `active_speakers`（与 LiveKit 的 `ActiveSpeakersChanged` 同语义）。
- **准入与权限（Token）**：签发 JWT（HS256），载荷参照 LiveKit 的 `VideoGrant`：
  `roomJoin` / `room` / `canPublish` / `canSubscribe` / `canPublishData` / `roomAdmin`。
  `AUTH_MODE` 三态（`off` / `optional` / `required`，默认 `off` 以便本地演示开箱可用）；
  `POST /token` 发放令牌（非 `development` 环境必须带 `X-API-Key`，用于脚本/运维直连）。
  **身份以令牌的 `sub` 为准**，启用鉴权后客户端自报昵称不可信；`publish` / `subscribe` / `chat` /
  数据面消息逐条校验权限——前端隐藏按钮只是体验，不是安全边界。
- **账号体系**：`POST /auth/login` 用户名+口令登录（argon2id 存哈希，HttpOnly 签名 Cookie 会话），
  `GET /auth/me` 恢复登录态，`POST /auth/logout` 退出；账号资料（昵称/用户名/密码/头像）见
  `docs/auth-api.md`。第一个主持人账号由 `ADMIN_USERNAME` / `ADMIN_PASSWORD` 在启动时引导。
  **自助注册跟随鉴权开关**：`AUTH_MODE != off` 时开放（即 `/auth/capabilities` 里
  `signupEnabled == authEnabled`，没有单独的 `ALLOW_SIGNUP` 变量）。
  **新注册账号一律是 `member`**——角色只由服务端判定，接口不接受客户端指定。
- **主持人管理（`moderate`）**：需要 `roomAdmin` 权限。
  - `mute` → `Room.ForceMute`：服务端**停止转发**该参与者的音频轨。SFU 不解析媒体，
    "不转发"才是真正让对方听不见的做法，同时省下行带宽；被静音者会收到 `force_mute` 以更新 UI。
  - `kick` → 先 `Leave` 再关闭其连接，并把连接标记为"主动离开"——否则被踢者会在恢复宽限期内回来。
- **数据通道（SCTP 数据面）**：客户端在 pub 连接上创建通道 `easylive`（客户端是该连接的 offerer），
  服务端在 `OnDataChannel` 里接收，并**在同一条 SCTP 关联上反向开一条** `easylive-s2c` 用于推送——
  DCEP OPEN 走带内信令，因此**不需要重新协商**（sub 连接上的 offer 流程很敏感，能不动就不动）。
  数据面上的消息与信令是**两套结构**（`protocol.DataMessage`）：

  | 数据面消息 | 服务端行为 |
  |---|---|
  | `reaction`（`{emoji}`） | **只中继给其他人**，不保存——瞬时事件，丢了无所谓 |
  | `raise_hand`（`{raised}`） | 记入房间状态并广播 `hand_state`——状态必须可靠、可恢复、新人可见 |

  设计原则：**瞬时事件走数据面（低延迟、可丢），状态变更走信令面（可靠、进快照）**。
  混用会让表情这类高频小消息挤占心跳与重连快照的队列。
  `DataMessage.FromID` 由服务端在中继时填充，客户端无法伪造他人身份。

  > **现状（2026-10 起，比上面这条原则更保守）**：表情 / 弹幕 / 互动动效（`reaction`）在浏览器上
  > 出现过"服务端日志显示已送达、对端页面却收不到"的情况，前端已改为**走信令面**（`flash`），
  > 服务端广播 `flash_message`（发送者自己也收到，所以前端不做本地回显）。
  > 数据面目前只剩 `raise_hand` 上报，且失败时回退到信令 `hand_state`。服务端仍支持 `reaction` 中继，
  > 但当前客户端不再使用——低延迟不是这里的主要矛盾，**送达可靠**才是。
- `unpublish` 用于停止发布某条轨道（如结束屏幕共享）。**发布者也会收到自己轨道的 `track_published`**，
  否则它不知道自己的服务端 trackId，也就无法撤销这条轨道（表现为别人永远看到最后一帧）。
- 轨道的生命周期只有两个出口：发布者主动 `unpublish`，或转发热路径结束（发布者断开等）时自动下线；
  两条路都会广播 `track_unpublished`，且**幂等**。
- `publish` 的 `screenStreamId` 传递当前共享流的 MediaStream ID。SFU 将同一流的画面与系统声音都标为 `source=screen`，按 `kind=video|audio` 区分，音视频到达顺序不影响归类。老客户端仍可用单次 `source` 提示标识屏幕视频。
- 若断开时订阅 offer 仍在等待 answer，恢复时服务端在 `joined` 中返回 `resetMedia=true`。客户端保留参会者身份并重建媒体连接。

除音视频之外，协议还有四组消息（同样是扁平结构，按 `type` 区分）：

| 分组 | 客户端 → 服务端 | 服务端 → 客户端 | 语义 |
|---|---|---|---|
| 弹幕 / 互动 | `flash` | `flash_message` | 表情浮层 / 弹幕（`emoji + text`）/ 互动动效（`kind="action"`）；服务端广播给房间**所有人**（含发送者） |
| 白板 | `whiteboard` | `whiteboard_op` | 一笔一条消息。服务端校验工具白名单、把坐标夹到 `[0,1]`（NaN/Inf 直接判非法）、补 `by` / `seq` 后广播，并记进房间快照——迟到者看到的是完整白板而不是空白板。上限：每房间 600 条操作、单笔 400 点、单连接 30 条/秒 |
| 录制 | `record` | `recording_state` | 主持人 `start` / `stop`（服务端强制校验 `roomAdmin`）；状态随 `joined` 快照下发，中途入会者也能看到红点 |
| AI | `ai_summary` | `ai_summary_state` / `ai_summary_update` / `ai_agent_state` | 实时纪要与问答助手状态。问答没有单独的消息类型：在聊天里发 `@AI 问题` 触发，文字回答走 `chat_message`（发送者为 AI 助手），语音由 AI 的虚拟音频轨提供 |

## 媒体面设计要点

1. **每个参与者两条 PeerConnection**：`pub`（客户端 offer / 服务端 answer）与 `sub`（服务端 offer / 客户端 answer）。
   职责分离后两端各自永远是固定角色，**彻底避免重复协商（glare）**，也便于独立重协商。
2. **单端口 UDP mux**：所有连接共用 `${MEDIA_UDP_PORT}`，防火墙/安全组只开一个 UDP 口。
   必须配 `SFU_ADVERTISE_IP`，否则容器/内网地址会被广播出去，浏览器连不上。
3. **按需转发**：一条轨道对应一个 `TrackLocalStaticRTP`，把它 `AddTrack` 到每个订阅者的 sub 连接，
   Pion 会把 `WriteRTP` 的包扇出给所有绑定；**没有订阅者时包直接丢弃**——这就是"轻量"的核心。
4. **关键帧**：新订阅者建立时会向发布者回 PLI，否则要等发布者下一个自然关键帧（表现为黑屏）。
5. **RTCP 排空**：`AddTrack` 后必须持续 `sender.Read()`，否则 Pion 内部管道会阻塞。

## 会议录制（转发即录制，零转码）

**开启**：**默认就是开的**（`RECORD_ENABLED` 默认 `true`；要关显式设 `RECORD_ENABLED=false`，启动日志会报"录制=开/关"）。
可选 `RECORD_DIR`（默认 `recordings/`）。**主持人在工具栏点"录制"**即可开始/停止；房间空了会自动收尾。
录制红点**本房间全员可见**（状态随 `joined` 快照下发，中途入会的人也看得到）；别的房间不会亮红点——
录制状态按房间隔离，**多房间可以同时录制，互不影响**。

> **权限口径**：`handleRecord` 由服务端强制校验 `roomAdmin`（前端只对主持人显示按钮，那只是体验）。
> 停止也只影响**本房间自己**的会话——曾有一版既不校验权限、`stop` 也不看归属，
> 结果非主持人能手工发消息开录、还能停掉别的房间正在进行的录制。

> 早先这个开关默认 `false`，表现为"主持人在菜单里看得到录制、一按就失败"。
> 现在的原则见 **[docs/feature-flags.md](docs/feature-flags.md)**：功能开关默认站在"可用"的一侧，
> 且启动日志会明说每个开关的状态。

**为什么这么设计**

1. **转发即录制**：录制挂在转发热路径的**旁路**上——把已经在转发的 RTP 多写一份到磁盘，不解码、不转码、不混流。
   静音时仍然读取 RTP，但不将静音期间的包送入录制、转写或下行转发。
   开始录制前检查现有轨道的实际编码，仅支持 VP8 和 Opus。录制中新增的其他编码轨道会跳过并记录日志。
2. **绝不阻塞转发**：每条轨道一个后台写协程 + 有界队列（120 包）。磁盘跟不上就**丢帧并计数**（日志与清单里都能看到），
   绝不让参会者的画面卡住——这是本项目的铁律。
3. **产物是标准容器**：视频写 **IVF**（VP8 原生封装）、音频写 **Ogg/Opus**，两者都能被 ffmpeg/VLC 直接读。
   IVF 使用 1/90000 的时间基，文件头保存帧数。部分工具会把帧数当作时间刻度，导致原始文件时长显示偏短。
   核对时长请查看清单、包时间戳或转封装后的 WebM。音视频从首个有效样本起累计时间，支持 RTP 时间戳自然回绕。
4. **帧的正确性**：帧起点按 VP8 描述符的 S 位判定（不是 marker），帧内按序列号装配、重复包去重，
   缺包/时间戳倒退的整帧直接丢弃——宁可少一帧，也不给播放器喂坏数据（三点都来自真实抓包分析）。
5. **挂上录制时主动回 PLI**：与"新订阅者上线要关键帧"同理，否则"开始录制"之后可能好几秒里文件都是 0 字节。
6. **一次录制 = 一个会话**：每次开始建一个目录（`20261015-203249-<房间>`），内含每轨一个文件与 `manifest.json`
   （文件、大小、帧数、丢帧、时长、现成的 ffmpeg 命令）。清单**原子写入**，进程被强杀也留得下可用记录。
7. **会话按房间隔离**：录制开关是房间级 API，同一节点上多个房间可以各自录制、互不影响。
   停止/空房回收只收尾**本房间**的写入器与清单（早期全局单会话的实现会让两个房间串台，
   见 `mediarec/manager.go` 里 `sessions` 的注释与 `sfu/record_test.go` 的回归测试）。
8. **停止录制不会伤害转发**：写入器用独立 stop 信号收尾、`frames` 队列永不 close，
   热路径的 `Write` 不会撞上已关闭的 channel；录制期间收到的包会先克隆再入队，
   避免与热路径改写 RTP 头构成数据竞争。

**取回与播放**

浏览器 `<video>` **不支持 IVF 容器**，所以不做内置播放器，而是给出零转码命令（界面"复制转码命令"一键复制）：

```bash
# 单轨转封装（实测：vp8 → webm，时长正确、解码零错误）
ffmpeg -i 203249.686-<房间>-<参与者>-camera.ivf -c:v copy out-video.webm
ffmpeg -i 203249.686-<房间>-<参与者>-microphone.ogg -c:a copy out-audio.webm

# 画面 + 声音合成一条（实测：vp8 + opus，8.62s）
ffmpeg -i <camera>.ivf -i <microphone>.ogg -c copy -shortest out.webm
```

> 容器必须是 **WebM**：VP8 塞不进 MP4（ffmpeg 报 `Could not find tag for codec vp8`）。
> 这是"服务端零转码"的代价：转封装在使用者本机做。为了"能直接预览"而在服务端引入转码或自研 muxer，
> 会违背本项目的轻量定位。

**HTTP 接口**

| 接口 | 说明 |
|---|---|
| `GET /recordings` | 会话列表（含当前是否在录、每轨文件的大小/时长/帧数/丢帧）|
| `GET /recordings/:session/:file` | 下载原始文件（只允许白名单字符，`..` 一律拒绝）|

> 三处容易漏的配置：
> - **开发环境**：`vite.config.ts` 的代理要包含 `/recordings`（已加）。
> - **生产环境 nginx**：反代配置同样要加 `/recordings`，与 `/ws`、`/ice`、`/token` 并列；漏了前端会 404。
> - 非 `development` 环境下两个接口都需要 `X-API-Key`（与 `/token` 同一个 `TOKEN_API_KEY`）——
>   录制文件就是会议内容，属于敏感数据。

## 已验证

**2026-10-19 在本机（macOS / arm64 / Go 1.26.0）实跑**：

| 项目 | 结果 |
|---|---|
| `gofmt -l .` | 无输出 |
| `go vet ./...` | 通过（无输出） |
| `go build ./...` | 通过 |
| `go test ./...` | 11 个包全部 PASS。`signaling` 约 10s，含真实 Pion 客户端的 e2e：媒体转发（订阅端实收 RTP）、屏幕共享关键帧、轨道下线、断线恢复（含 `resetMedia`）、数据通道双向中继、活跃说话人、鉴权、GraphQL |
| `go test -race ./...` | 全部 PASS（`make test` 已默认带 `-race`）：并发收尾/订阅幂等/多房间录制均有回归测试 |
| 前端配套 | 在 `easylive-web` 下 `npx tsc --noEmit` 通过 |

**此前实测、本次未复跑**（都依赖真实部署环境，需要时按对应章节的步骤重来）：

| 项目 | 结果 |
|---|---|
| 运行期 | `/healthz` 返回 JSON 指标；数据库不可用时降级继续（媒体不受影响）；`SIGTERM` 优雅退出正常 |
| 数据层 | `make db-check` 把 Ent 与 sqlc 的写入/聚合/时间桶逐项跑通；连库集成测试见「数据层」一节 |
| 录制 | 真实会议产出的 IVF 能被 ffmpeg 零转码转成 WebM，时长与解码正确 |

## 尚未实现 / 已知限制

> 这份清单按**当前代码**核实过（2026-11-16）。已经做完的里程碑不再列在这里——
> 断线重连（M4）见「信令协议速览」，gqlgen（M3）见「GraphQL 接口」，鉴权与账号体系见「准入与权限」。
>
> 一个反例值得记下来：本段此前长期写着"断线重连未实现 / gqlgen 未接入 / `/ws` 未校验 token"，
> 而这三项代码与测试都已交付。**文档落后于代码，会让人重做已经做完的事**——所以这里只写核实过的缺口。

### 已完成（此前清单里的旧项）

- [x] **断线重连（M4）**：`resumeToken` + 30s 宽限期 + `resetMedia`，`signaling/e2e_resume_test.go` 覆盖
- [x] **gqlgen 接入（M3）**：`graph/` 下 4 个查询 + 3 个变更，resolver 全部真实实现
- [x] **`/ws` 鉴权**：JWT `VideoGrant` 三态（off/optional/required），逐条消息校验权限，`signaling/e2e_auth_test.go` 覆盖

### 功能缺口

- [ ] **GOP 缓存**：服务端不缓存关键帧，新订阅者需要等待发布端返回首个可解码的关键帧。
      `sfu/track.go` 按每条订阅绑定的出向 SSRC 处理 PLI/FIR，向对应的发布者请求关键帧。
      订阅端反馈按发布轨道限频，最小间隔为 400 ms。
- [ ] **NACK 抑制**：只用了 Pion 默认拦截器（NACK responder / RTCP Report / TWCC），
      没有按轨道做重传抑制或聚合。
- [ ] **simulcast / 自适应码率**：每位发布者只有一路码流，弱网订阅者只能整路丢帧，无法按人降层。
- [ ] **服务端订阅腿拥塞控制**：服务端只转发、不终结带宽估计。
      而且转发热路径会**剥掉发布者带来的 RTP 头扩展**（扩展 ID 是每条连接各自协商的，Pion 不重写 ID，
      不剥会让 Chrome 整包静默丢弃），订阅端因此拿不到 TWCC / abs-send-time，
      浏览器自己的接收侧带宽估计会退化——这是修掉"媒体到了但 framesDecoded 为 0"之后付出的已知代价。
- [ ] **房间口令**：代码里没有房间级口令（没有 `room_password` / `passcode` 之类的字段）。
      准入是 JWT 的 `roomJoin` + `room` grant；要做"输口令进会"得自己加一层。
      如果论文里需要"房间私密性"，这是还没补上的那一块。
- [ ] **容量隔离**：目前只有三道上限——`ROOM_MAX_PARTICIPANTS`（默认 16）、
      `WS_MAX_CONNECTIONS`（默认 200）、`HTTP_RATE_LIMIT_PER_IP`（默认每秒 50 次/IP，`/ws` 不受它限制）。
      缺：房间总数上限、每房间带宽/轨道配额、单发布者上行配额。
      一个房间打满上行会拖累同一进程里的其他房间（共用事件循环与网卡）。
      录制本身已按房间隔离，不再是容量瓶颈。
- [ ] **水平扩展**：媒体与房间状态都在进程内存里（ADR D8 的取舍），因此**只能单节点**。
      多节点需要房间归属路由 + 跨节点转发，不在当前设计范围内。

### 已知的指标口径边界

`metric_samples` 的质量列（`avg_rtt_ms` / `avg_loss_rate` / `avg_in_kbps`）由客户端上报的
`client_metrics` 填充（`sfu.Room.SetClientQuality` 校验后记入房间状态，采样器取未过期样本的平均值写库）：
服务端本身不解码媒体、也不逐包测 RTT，所以这些数反映的是**客户端视角**的链路质量。
口径见 `docs/evaluation.md`——写论文引用这些数字时必须以该文档的边界为准。

## 常见坑

| 现象 | 原因 |
|---|---|
| 浏览器能连上信令但一直黑屏 | 没设 `SFU_ADVERTISE_IP`（广播了容器内网地址），或 UDP 端口没放通 |
| 局域网手机无法开摄像头 | 页面不是 HTTPS（`localhost` 例外） |
| compose 报 `env file .env not found` | 忘了 `cp .env.example .env` |
| 容器内 `docker compose` 不可用 | devcontainer 里没有 docker CLI，用宿主机的 `make up/logs` |
| 第二个 `publish` 报错 | 已支持重协商；若报错检查客户端是否在 `have-local-offer` 状态下重复发 offer |
