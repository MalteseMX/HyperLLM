# HyperLLM 技术设计指导文档总纲

本目录（`docs/`）定义 HyperLLM 平台的**范围边界、系统架构、四层模块依赖、存储契约、协议语义、统一 `snake_case` 契约与 Go 语言工程实现规范**，是全仓库研发与验证的唯一事实来源（Single Source of Truth）。

---

## 1. 系统定位与核心能力范围

HyperLLM 是面向高并发生产场景的**多协议大模型推理网关、实时计费结算与风控归档审计平台**。核心业务与技术范围包括：

1. **三协议 3×3 全矩阵互转**：原生支持 **OpenAI Chat Completions**（`/v1/chat/completions`）、**OpenAI Responses**（`/v1/responses`）、**Anthropic Messages**（`/v1/messages`）任意入站与出站组合的同步及 SSE 流式转换，严格保持消息与内容块顺序、并行工具调用/结果分组、思考（Thinking / Reasoning）加密回放及请求级指令语义。
2. **多租户与双控制面隔离**：提供面向平台运营方的 **Admin 控制面**（目录、路由、定价、钱包管理与调账、原文抽查、全局审计）与面向租户自服务的 **Console 控制面**（工作区、三级成员 RBAC、项目、API Key、实时余额、脱敏请求日志），双端账号与会话物理隔离，内置 TOTP 二步验证与一次性恢复码。
3. **高吞吐实时预扣费与异步幂等结算**：基于 $10^{-8}$ 定点数整数运算、Redis Lua 原子预扣/结算/释放、Kafka 结算事件流、本地磁盘 WAL 容灾以及 Worker 分区水位事务聚合入账。
4. **多策略智能路由与弹性容错**：无锁内存配置快照与 Redis Pub/Sub 秒级热更新（+ 30s 定时兜底）、19 项协议/模型能力门禁、5 种路由策略（优先级加权、最小在途、最低延迟、成本优先、前缀缓存粘性）、单路由并发限流、被动熔断探测与首包前故障转移重试。
5. **ZDR 合规微块级归档与可观测体系**：请求体与流式重组响应生命周期解耦，采用 2 MiB / 50 ms 微块级 Zstd 压缩本地落盘并异步上传至 RustFS（S3 兼容对象存储），按 `standard`（90 天）、`zdr`（7 天）、`zdr_flagged`（30 天）自动生命周期过期；脱敏指标与归档指针异步批量写入 ClickHouse，支持 Admin 按 HTTP Byte-Range 毫秒级单条调阅并强制记录审计日志。

### 非范围（Out of Scope）

- 不内置在线支付网关收单（充值/扣款通过 Admin 钱包调账接口或外部财务系统对接该接口完成）；
- 不在网关进程内执行模型权重推理或重型 Tokenizer 分词模型加载（预扣估算采用零分配 UTF-8 码点统计，结算优先采用上游真实 Usage）；
- 不向 Console 租户端暴露任何请求/响应正文读取接口（编译期物理级 ZDR 隐私隔离）。

---

## 2. 性能与资源验收基线（SLA）

单网关实例在 **`4 vCPU / 8 GiB RAM / 0 Swap`**（Linux `cgroup v2` 硬限制）且**全链路功能全部开启**（跨协议 100k input tokens / 1k output tokens 流式转发 + Redis 预扣结算 + Kafka 日志 + 微块 Zstd 归档）条件下的设计目标：

| 指标 | 设计基线要求 |
|---|---|
| 并发长连接 SSE 流 | `>= 5,000` 条活跃并发流（单流持续 ~5s，200 tok/s） |
| 持续吞吐（RPS） | `>= 850` 完成请求/秒（聚合输出 `>= 850,000` tok/s） |
| 首字延迟（TTFT `p99`） | 2,000 并发下 `<= 100 ms`；5,000 极限并发下 `<= 500 ms` |
| 单流解码速率（`decode_tps p01`） | `>= 190 tok/s`（相对上游 200 tok/s 背压损耗 `< 5%`） |
| 内存与稳定性 | 常驻 RSS `<= 2.5 GiB`；**0 错误、0 OOM、0 归档丢弃、0 账务丢失** |

---

## 3. 运行时拓扑与五入口分工

```mermaid
flowchart TB
    subgraph Clients["调用方与浏览器"]
        SDK["AI 应用 / OpenAI & Anthropic SDK"]
        AdminUI["Admin 前端 (React)"]
        ConsoleUI["Console 前端 (React)"]
    end

    subgraph ControlPlane["双控制面 (Go HTTP Services)"]
        AdminSvc["admin (:8081)<br/>平台运营 API"]
        ConsoleSvc["console (:8082)<br/>租户自服务 API"]
    end

    subgraph DataPlane["数据面、异步面与运维迁移 (Go Services)"]
        GatewaySvc["gateway (:8080)<br/>多协议流式网关"]
        WorkerSvc["worker<br/>Kafka 批处理消费服务"]
        MigrateCmd["migrate (CLI / Job)<br/>goose 数据库迁移"]
    end

    subgraph Infra["存储与消息基础设施"]
        PG[("PostgreSQL 18+<br/>主数据 / 钱包 / 流水 / 审计")]
        RD[("Redis (AOF/noeviction)<br/>鉴权缓存 / 实时余额 / Hold / PubSub")]
        KF[["Kafka (KRaft)<br/>billing.v1 / usage.v1"]]
        CH[("ClickHouse 25.8+<br/>request_log 时序检索")]
        S3[("RustFS (S3)<br/>.seg 微块 Zstd 归档")]
    end

    SDK -->|"POST /v1/{chat/completions,responses,messages}"| GatewaySvc
    AdminUI -->|"/api -> /v1/admin/*"| AdminSvc
    ConsoleUI -->|"/api -> /v1/console/*"| ConsoleSvc

    MigrateCmd -->|"goose up / status / down"| PG

    AdminSvc --> PG
    AdminSvc -->|"缓存失效 / 调账 / 配置变更 PubSub"| RD
    AdminSvc --> CH
    AdminSvc -->|"Byte-Range 单条解压"| S3

    ConsoleSvc --> PG
    ConsoleSvc -->|"缓存失效 / 实时余额"| RD
    ConsoleSvc --> CH

    GatewaySvc -->|"冷缓存回源 / 快照加载 (只读)"| PG
    GatewaySvc <-->|"Lua 预扣结算 / Key 缓存 / 订阅 PubSub"| RD
    GatewaySvc -->|"结算事件 (含本地 WAL) & 请求日志"| KF
    GatewaySvc -->|"100MB/30s 段上传"| S3

    KF --> WorkerSvc
    WorkerSvc -->|"事务聚合扣账 + Offset 水位"| PG
    WorkerSvc -->|"Gzip JSONEachRow 批写"| CH
```

---

## 4. Go 技术栈选型、命名铁律与工程约束

### 4.1 标准技术选型

| 领域 | 选型 | 选型约束与理由 |
|---|---|---|
| 语言版本 | **Go 1.26+** | 利用现代标准库特性、低延迟 GC 表现与原生加密库 |
| 控制面 HTTP 框架 | **`github.com/gin-gonic/gin` + `go-playground/validator/v10`** | 仅用于 `transport/ginx`、`transport/adminhttp`、`transport/consolehttp`：路由分组、认证/RBAC 中间件、声明式参数校验（统一映射为 `snake_case` 字段错误） |
| 数据面 HTTP 服务端 | 标准库 **`net/http` (`http.ServeMux` + `http.ResponseController`)** | 仅用于 `transport/gatewayhttp` 与共享 `transport/httpserver`：**零 Gin 依赖**，`ResponseController` 原生支持按帧 `Flush` 与单次写入超时 `SetWriteDeadline` |
| HTTP 上游客户端 | 标准库 `net/http` 定制 `http.Transport` | 原生支持按 Host 连接池复用、`context.Context` 断连级联取消、精细化超时控制 |
| PostgreSQL 代码生成与驱动 | **`github.com/sqlc-dev/sqlc` + `github.com/jackc/pgx/v5` (`pgxpool`)** | 所有 SQL 维护在 `backend/internal/infra/postgres/queries/*.sql`，编译期由 `sqlc` 对齐 `backend/migrations/` 生成至 `sqlcdb`，**禁止在 Go 代码中手写业务 SQL 或手动 `rows.Scan`** |
| 数据库迁移 | **`github.com/pressly/goose/v3`**（`goose.Provider` + `lock.NewPostgresSessionLocker()` + `embed.FS`） | 迁移文件统一位于 `backend/migrations/*.sql`（`-- +goose Up` / `-- +goose Down`），同时作为 `sqlc` 唯一 Schema 输入源；生产通过独立 `cmd/migrate` 执行，开发态可选 `HYPERLLM_AUTO_MIGRATE=true` |
| Redis 客户端 | `github.com/redis/go-redis/v9` | 原生支持 `EVALSHA` Lua 脚本缓存自动回退、Pipeline 与 Pub/Sub（唯一配置热更新实时广播通道） |
| Kafka 客户端 | `github.com/twmb/franz-go` (`kgo`) | 纯 Go 零 CGo 依赖、幂等 Producer（`acks=all` + LZ4）、零拷贝批次拉取与手动 Offset 提交 |
| Zstd 压缩 | `github.com/klauspost/compress/zstd` | 纯 Go + SIMD 加速，支持复用 `zstd.Encoder` / `zstd.Decoder` 与写入 `Frame_Content_Size` |
| S3 / RustFS 客户端 | **`github.com/aws/aws-sdk-go-v2/service/s3`** | 官方模块化 SDK，强制开启 `UsePathStyle = true`，覆盖 `HeadBucket`、`CreateBucket`、`PutBucketLifecycleConfiguration`、`PutObject`、`GetObject`（`Range`） |
| ClickHouse 客户端 | 标准库 `net/http` 直连 ClickHouse HTTP 接口 (`:8123`) | Gzip 压缩 `FORMAT JSONEachRow` 批写 + `{param:Type}` 参数绑定流式读取 |
| 结构化日志与指标 | 标准库 `log/slog` + `prometheus/client_golang` | 全链路携带 `request_id`、`workspace_id`，严禁日志打印明文 API Key、密码、TOTP 密钥或请求/响应正文 |

### 4.2 后端统一 `snake_case` 命名铁律

1. **所有跨进程/对外契约一律使用 `snake_case`**：
   - 控制面 HTTP 请求体、响应体（含统一信封 `request_id` 与分页字段 `has_more`）、Query 参数、路径参数（如 `:workspace_id`、`:request_id`）、错误码、枚举值；
   - Redis 缓存 JSON（`CachedAPIKey`）、Kafka 事件 JSON（`BillingSettlementEvent`、`RequestLogEvent`）、S3 归档 JSON（`RequestArchivePayload`）、数据库 `audit_log` 的 `before_json` / `after_json`；
   - 结构化日志字段名（`request_id`、`workspace_id`、`duration_ms` 等）与 Prometheus 指标标签名。
2. **Go 语言标识符保持 Go 惯例**：包内类型、字段与方法按 Effective Go 使用 `MixedCaps`（如 `RequestID`、`WorkspaceID`），通过显式 struct tag（`json:"request_id"`、`form:"workspace_id"`、`uri:"workspace_id"`）映射为 `snake_case`。
3. **禁止直接序列化 `sqlcdb` 生成结构体**：`sqlc.yaml` 关闭 `emit_json_tags`，`transport` 层必须显式映射到独立的 `snake_case` DTO，避免数据库敏感列（如 `password_hash`、`credential_ciphertext`）意外泄漏。

### 4.3 核心 Go 实现铁律

1. **Goroutine-per-Stream 同步流模型**：禁止引入回调式响应式抽象。每条入站 HTTP/SSE 请求由标准库所在的单个协程从头到尾顺序驱动。
2. **全链路 `int64` 定点金额（Nano-Units）**：系统内所有金额计算与内存传递一律采用 `type Money int64`（单位 $10^{-8}$，即 `1.00000000` 对应 `100_000_000`）。禁止在网关热路径使用 `float64` 或大数堆对象；费率乘法统一通过 `math/bits.Mul64` 与 `math/bits.Div64` 进行 128 位无溢出定点运算。
3. **热路径零/低分配与安全释放边界**：
   - 入站请求体读取进单次预分配 `[]byte`，协议解析对大文本字段直接切片引用原始 UTF-8 字节（`RawText`）；
   - 一旦拿到上游 `200 OK` 响应头（确认不再首包前跨协议重试），立即投递 `raw_body` 至微块归档通道并置 `req = nil, rawBody = nil` 断开大内存引用，在 SSE 流持续期间严禁持有入站请求对象；
   - 每条 SSE 流从 `sync.Pool` 借用固定读缓冲（8 KiB）与出站帧合并缓冲（4 KiB），`defer` 归还（超大扩容块丢弃不回池）。
4. **防缓存击穿与后台协程可收敛**：所有 Redis 冷缓存回源 PostgreSQL 必须包裹 `singleflight.Group`；所有后台协程必须绑定根 `context.Context` 与 `sync.WaitGroup` / `errgroup.Group`，支持有界超时优雅停机。

---

## 5. 四层代码目录结构与依赖边界

```text
HyperLLM/
├── README.md                       # 仓库入口说明与快速命令
├── AGENTS.md                       # Agent 研发流程规范
├── CONTRIBUTING.md                 # Conventional Commits 与 Go/前端验证规范
├── backend/                        # Go 后端工程根目录（独立 go.mod）
│   ├── go.mod
│   ├── go.sum
│   ├── sqlc.yaml                   # sqlc 配置 (schema: migrations, queries: internal/infra/postgres/queries)
│   ├── migrations/                 # goose SQL 迁移文件 (00001_init.sql, -- +goose Up/Down) + embed.go
│   ├── cmd/
│   │   ├── migrate/                # 独立 goose 数据库迁移命令行 (up / status / down)
│   │   ├── gateway/                # 数据面网关入口 (:8080) — 零 Gin 依赖
│   │   ├── worker/                 # Kafka 结算与日志入库后台进程入口
│   │   ├── admin/                  # 平台运营控制面入口 (:8081)
│   │   └── console/                # 租户自服务控制面入口 (:8082)
│   └── internal/
│       ├── config/                 # .env 向上多级探测与统一 HYPERLLM_* 强类型配置校验
│       │
│       ├── domain/                 # 【第 1 层：纯领域核】实体、状态枚举、Money、计费公式、错误哨兵（零 I/O）
│       ├── protocol/               # 【第 1 层：协议核】Canonical IR、19 项能力矩阵、3 协议 Adapter、jsonx、SSE（零 I/O）
│       ├── crypto/                 # 【第 1 层：密码学核】PBKDF2、TOTP、恢复码、AES-256-GCM、拒绝采样 API Key
│       │
│       ├── infra/                  # 【基础设施适配器层】严格按中间件职责拆分
│       │   ├── postgres/
│       │   │   ├── queries/        # sqlc 参数化查询 (*.sql，含 :one/:many/:exec/:batchexec)
│       │   │   ├── sqlcdb/         # sqlc 自动生成强类型 Go 代码（禁止手改）
│       │   │   ├── migrator/       # goose.Provider + PostgresSessionLocker 迁移执行子包（与运行期仓储物理隔离）
│       │   │   ├── tx.go           # TxManager (pgx.Tx + sqlcdb.Queries.WithTx)
│       │   │   └── *repo.go        # 面向领域的薄仓储封装 (sqlcdb <-> domain 映射)
│       │   ├── redis/              # KeyBuilder、4 个内嵌 Lua 脚本、AuthCache、WalletStore、PubSub
│       │   ├── kafka/              # Topic 契约、事件序列化、幂等 Producer 与 Batch Consumer
│       │   ├── clickhouse/         # HTTP 建表、Gzip JSONEachRow 批写与流式分页查询
│       │   └── archive/            # aws-sdk-go-v2 S3 客户端与 SegmentArchiveBundler 微块 Zstd 打包引擎
│       │
│       ├── service/                # 【第 2 层：应用编排层】纯业务逻辑，零 Gin / net/http 依赖
│       │   ├── auth/               # 登录状态机、锁定、TOTP、恢复码、会话轮换（Admin/Console 共享）
│       │   ├── tenant/             # 工作区、三级 RBAC 与最后一名 Owner 不变量、项目、API Key + 缓存失效
│       │   ├── catalog/            # 供应商/凭据、上游模型、模型组、对外模型、路由、定价 + PubSub 广播
│       │   ├── billing/            # 钱包状态/余额查询、调账流水、网关预扣结算、本地 WAL、Worker 结算聚合
│       │   ├── audit/              # 同事务 AuditRecorder 与审计日志查询
│       │   ├── requestlog/         # ClickHouse 脱敏请求日志查询（Admin/Console 共享，无 archive 依赖）
│       │   └── payload/            # Admin 专属归档原文调阅 + 强制审计（唯一引入 infra/archive 的控制面服务）
│       │
│       ├── gateway/                # 【第 2 层：数据面核心引擎】
│       │   ├── snapshot/           # atomic.Pointer 无锁快照与 Redis PubSub + 30s 定时热更新
│       │   ├── router/             # 5 策略路由器、无锁并发令牌、三态被动熔断器
│       │   ├── upstream/           # 调优 http.Transport、首包前故障转移与逐帧空闲超时
│       │   └── pipeline/           # 8 阶段单协程同步流式转发编排
│       │
│       ├── worker/                 # 【第 2 层：异步消费引擎】Billing / Usage 批处理消费主循环
│       │
│       └── transport/              # 【第 3 层：HTTP 传输接入层】仅负责路由、中间件、DTO 校验与错误映射
│           ├── httpserver/         # 纯 net/http Server 优雅停机与 RequestID 上下文（零 Gin 依赖）
│           ├── ginx/               # Gin 引擎、ApiEnvelope、validator snake_case 字段翻译、通用中间件
│           ├── adminhttp/          # Admin Gin 路由组、AdminAuth/SuperAdmin 中间件、DTO 与 Handlers
│           ├── consolehttp/        # Console Gin 路由组、UserAuth/WorkspaceRBAC 中间件、DTO 与 Handlers
│           └── gatewayhttp/        # 纯 net/http 推理入口 (/v1/*) 与运维端点 (/healthz /readyz /metrics)
├── frontend/                       # pnpm Workspace 前端工程根目录
│   ├── package.json                # 统一 typecheck / lint / test / build / dev 脚本
│   ├── pnpm-workspace.yaml         # shared / admin / console 工作区清单
│   ├── shared/                     # @hyperllm/shared Apple HIG 令牌、API 客户端、认证与通用 UI
│   ├── admin/                      # Admin 管理后台前端 (:5173 -> /v1/admin/*, 63 接口)
│   └── console/                    # Console 租户控制台前端 (:5174 -> /v1/console/*, 27 接口)
├── benchmark/
│   ├── cmd/upstream/               # Linux io_uring 高吞吐模拟上游服务
│   └── cmd/load/                   # 无锁对数直方图压测客户端
├── infra/
│   └── clickhouse/                 # 容器初始化 SQL
├── docs/                           # 本技术设计指导文档集
└── docker-compose.yaml             # 本地五中间件编排
```

### 包依赖单向硬约束（编译期可验证）

1. **`domain`、`protocol`、`crypto` 零外部 I/O 依赖**：严禁依赖 `infra/*`、`service/*`、`transport/*` 或任何 HTTP 框架；
2. **控制面与数据面 HTTP 物理隔离**：`cmd/gateway` 与 `transport/gatewayhttp`、 `transport/httpserver` **严禁**引入 `github.com/gin-gonic/gin` 或 `transport/ginx`（可通过 `go list -deps ./cmd/gateway` 校验）；
3. **ZDR 租户隐私编译期隔离**：`cmd/console`、`transport/consolehttp` 及 `service/requestlog` **严禁**引入 `internal/infra/archive` 或 `internal/service/payload`（可通过 `go list -deps ./cmd/console` 校验）；
4. **应用层与传输层解耦**：`service/*`、`gateway/*`、`worker` 严禁依赖 `gin` 或 `transport/*`；HTTP 状态码与 `ApiEnvelope` 封装只存在于 `transport/*`；
5. **网关数据面只读 PG**：`gateway/*` 仅只读访问 PG 快照与鉴权回源，**严禁**在请求路径执行任何 PG 写操作，且 `cmd/gateway` 永不执行 DDL 迁移；
6. **唯一 SQL 入口**：所有 PostgreSQL SQL 必须维护在 `backend/internal/infra/postgres/queries/*.sql` 并经 `sqlc generate` 生成至 `sqlcdb`，严禁在 `.go` 文件中手写业务 SQL 字符串。

---

## 6. 统一环境变量契约（`HYPERLLM_*`）

所有环境变量统一使用 `HYPERLLM_` 前缀，加载顺序为**进程环境变量优先，缺失时向上探测最近 `.env` 补齐**（不覆盖已有环境变量）：

| 分组 | 环境变量名 | 默认值 | 说明 |
|---|---|---|---|
| **通用** | `HYPERLLM_ENV` | `local` | 运行环境标识（用于 Redis 键前缀 `hyperllm:{env}:`，不得含 `:` 或空白） |
| | `HYPERLLM_NODE_ID` | `hostname` | 网关节点标识（用于微块归档段文件命名） |
| | `HYPERLLM_LOG_LEVEL` | `info` | `debug` / `info` / `warn` / `error` |
| **监听地址** | `HYPERLLM_GATEWAY_ADDR` | `:8080` | `gateway` HTTP 监听地址 |
| | `HYPERLLM_ADMIN_ADDR` | `:8081` | `admin` HTTP 监听地址 |
| | `HYPERLLM_CONSOLE_ADDR` | `:8082` | `console` HTTP 监听地址 |
| **PostgreSQL** | `HYPERLLM_POSTGRES_DSN` | 无（必填） | PostgreSQL 18+ 连接串（`postgres://...`） |
| | `HYPERLLM_AUTO_MIGRATE` | `false` | 开发态开关：`true` 时允许控制面/Worker 启动执行 `goose` 迁移；生产环境必须为 `false` 并通过 `cmd/migrate` 执行 |
| **Redis** | `HYPERLLM_REDIS_ADDR` | `127.0.0.1:6379` | Redis 地址 |
| | `HYPERLLM_REDIS_PASSWORD` | `""` | Redis 密码 |
| | `HYPERLLM_REDIS_DB` | `0` | Redis DB 编号 |
| **Kafka** | `HYPERLLM_KAFKA_BROKERS` | `127.0.0.1:9092` | 逗号分隔的 Kafka Broker 列表 |
| **ClickHouse** | `HYPERLLM_CLICKHOUSE_URL` | `http://127.0.0.1:8123` | ClickHouse HTTP 地址 |
| | `HYPERLLM_CLICKHOUSE_DATABASE` | `hyperllm` | ClickHouse 数据库名 |
| | `HYPERLLM_CLICKHOUSE_USER` | `default` | ClickHouse 用户名 |
| | `HYPERLLM_CLICKHOUSE_PASSWORD` | `""` | ClickHouse 密码 |
| **RustFS / S3** | `HYPERLLM_ARCHIVE_ENABLED` | `true` | 是否开启微块归档 |
| | `HYPERLLM_ARCHIVE_ENDPOINT` | `http://127.0.0.1:9000` | RustFS / S3 Endpoint URL |
| | `HYPERLLM_ARCHIVE_REGION` | `us-east-1` | S3 Region |
| | `HYPERLLM_ARCHIVE_BUCKET` | `hyperllm-archive` | 归档 Bucket 名称 |
| | `HYPERLLM_ARCHIVE_ACCESS_KEY` | `""` | S3 Access Key |
| | `HYPERLLM_ARCHIVE_SECRET_KEY` | `""` | S3 Secret Key |
| | `HYPERLLM_ARCHIVE_SPOOL_DIR` | `./data/archive-spool` | 本地 NVMe 暂存目录（严禁使用 `/tmp` `tmpfs`） |
| **安全与凭据** | `HYPERLLM_CREDENTIAL_KEY` | `""` | Base64 编码的 32 字节 AES-256-GCM 主密钥 |
| | `HYPERLLM_CREDENTIAL_KEY_VERSION` | `v1` | 当前加密密钥版本号 |
| | `HYPERLLM_CREDENTIAL_PREVIOUS_KEYS` | `""` | 轮换旧密钥环（格式 `v0:<base64>,...`） |
| | `HYPERLLM_BOOTSTRAP_ADMIN_EMAIL` | `""` | Admin 首次启动自动创建的 `super_admin` 邮箱 |
| | `HYPERLLM_BOOTSTRAP_ADMIN_PASSWORD` | `""` | Admin 首次启动自动创建的 `super_admin` 密码 |
| **网关与计费** | `HYPERLLM_MAX_REQUEST_BODY_BYTES` | `2097152` | 入站推理请求体硬上限（默认 2 MiB） |
| | `HYPERLLM_UPSTREAM_MAX_CONNS_PER_HOST` | `4096` | 单上游 Host 最大并发连接数 |
| | `HYPERLLM_UPSTREAM_HEADER_TIMEOUT` | `60s` | 上游首包响应头超时 |
| | `HYPERLLM_UPSTREAM_IDLE_READ_TIMEOUT` | `120s` | 流式逐帧最大静默超时 |
| | `HYPERLLM_MAX_UPSTREAM_ATTEMPTS` | `3` | 首包前故障转移最大尝试次数 |
| | `HYPERLLM_SYSTEM_ADMISSION_LIMIT_UNITS` | `0` | 系统授信透支额度（$10^{-8}$ 单位整数） |
| | `HYPERLLM_BILLING_WAL_DIR` | `./data/billing-wal` | 本地计费 WAL 磁盘目录 |
| | `HYPERLLM_BILLING_WAL_MAX_PENDING` | `10000` | WAL 积压背压上限 |

---

## 7. 分册技术设计文档索引

开发任意模块前，必须先阅读本总纲及对应的分册设计指导文档：

| 文档路径 | 覆盖模块与核心技术指导内容 |
|---|---|
| [`docs/storage-and-schema.md`](storage-and-schema.md) | PostgreSQL 18 完整表结构、索引与 `goose` 迁移规范、`sqlc` 代码生成、ClickHouse 表结构、Redis 键空间、Kafka Topic 与 `snake_case` 事件 Schema、RustFS/S3 布局与生命周期 |
| [`docs/security-and-auth.md`](security-and-auth.md) | PBKDF2、AES-256-GCM、TOTP 与 HTTP 428 状态机、恢复码、Token 轮换、`sk-` 拒绝采样 API Key、Admin (`super_admin`/`admin`) 与 Console 三级 RBAC 权限矩阵、同事务操作审计 |
| [`docs/protocol-engine.md`](protocol-engine.md) | 3×3 跨协议 IR 类型体系、19 项能力矩阵、未知字段白名单、工具结果分组/拆分算法、Thinking 回放隔离、请求级指令投影、四桶无重叠 Usage 归一化、零分配流式 JSON 与字节级 SSE 编解码 |
| [`docs/gateway-and-routing.md`](gateway-and-routing.md) | 网关 8 阶段流水线与安全内存释放边界、无锁快照与 Redis Pub/Sub + 30s 热更新、5 种路由策略、CAS 并发限流、三态熔断、首包前故障转移、上游 URL 拼接规则与流式断连计费策略 |
| [`docs/billing-and-archive.md`](billing-and-archive.md) | `int64` $10^{-8}$ 定点运算与 128 位防溢出计费公式、SWAR UTF-8 码点预估、4 个 Redis Lua 脚本、本地双文件轮转 WAL、Worker 水位表事务 Exactly-Once 聚合扣账、微块 Zstd 解耦归档与 ZDR 风控保留策略 |
| [`docs/control-plane-and-frontend.md`](control-plane-and-frontend.md) | 统一 `snake_case` `ApiEnvelope` 与 `has_more` 分页契约、错误码规范、Admin 全部 63 个接口与 Console 全部 27 个接口契约、React 双前端架构、Linux `io_uring` 压测套件与 4C8G 验收方法 |
