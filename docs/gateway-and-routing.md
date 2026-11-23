# 网关数据面、动态快照与智能路由调度实现指南

本文档规定 `backend/internal/transport/gatewayhttp`（纯 `net/http` 接入层，零 Gin 依赖）与 `backend/internal/gateway/{snapshot,router,upstream,pipeline}`（数据面核心引擎）的工程实现细节，涵盖单协程同步请求/流式转发管道、安全内存释放边界、无锁动态配置快照、五种路由调度算法、并发限流、三态被动熔断器、首包前故障转移以及高并发 `http.Transport` 调优。

---

## 1. 数据面 8 阶段请求执行流水线（`internal/gateway/pipeline`）

网关监听 `HYPERLLM_GATEWAY_ADDR`（默认 `:8080`），暴露三个推理入口：
- `POST /v1/chat/completions` $\rightarrow$ 入站协议 `ProtocolOpenAIChat`
- `POST /v1/responses` $\rightarrow$ 入站协议 `ProtocolOpenAIResponses`
- `POST /v1/messages` $\rightarrow$ 入站协议 `ProtocolAnthropicMessages`

以及运维端点 `GET /healthz`（存活）、`GET /readyz`（Redis 与快照就绪）、`GET /metrics`（Prometheus 指标）。

### 1.1 Goroutine-per-Stream 顺序执行与安全内存释放边界

每条请求由 `net/http` 为该连接分配的单个协程顺序执行，**严禁为单条流额外派生读写中转协程**（零跨协程 Channel 拷贝）。

**关键内存释放时序**：为了同时支持**首包前跨协议故障转移重试**（需要重新序列化不同协议的出站请求）与**长时 SSE 流期间零持有入站大内存**，`rawBody` 与 `req` 必须在**收到上游 `200 OK` 响应头（确认不再重试、进入响应读取/流式循环前）立即投递归档并置 `nil` 释放**。

```mermaid
sequenceDiagram
    participant Client as 下游客户端
    participant GW as Gateway 请求协程
    participant RD as Redis (Cache & Lua)
    participant UP as 上游供应商
    participant BG as 异步归档 / Kafka 通道

    Client->>GW: POST /v1/messages (UTF-8 JSON Body)
    Note over GW: [1] Request-ID (UUIDv7) + 鉴权提取
    GW->>RD: GET auth:key:{sha256_hex} (冷未命中经 singleflight 回源 PG)
    Note over GW: [2] 有界读取 rawBody (<=2MiB)<br/>Utf8Cursor 零拷贝解析为 protocol.Request
    Note over GW: [3] 提取 RequestFeatures & StickyKey<br/>Snapshot 无锁选路 + CAS 获取并发令牌
    GW->>RD: [4] UTF-8 码点预估 + hold_reserve.lua 原子预扣
    loop [5] 首包前上游尝试 (最多 MaxUpstreamAttempts 次)
        Note over GW: 序列化出站请求至池化 outReqBuf<br/>拼接 route.BaseURL + protocol.UpstreamPath()
        GW->>UP: 发送上游 HTTP 请求 (携带 r.Context())
        alt 上游建连失败或返回可重试错误 (429/5xx，尚未向客户端写头)
            Note over GW: 标记路由失败 & 释放并发令牌<br/>切下一候选路由重试 (复用 Hold；跨协议则用 req 重新序列化)
        else 上游返回 200 OK 响应头
            Note over GW: 确认不再重试：前置风控判定后立即异步投递 rawBody 归档<br/>提取轻量 StreamWriteContext，置 req = nil, rawBody = nil 彻底脱钩!
        end
    end
    loop [6] SSE 流式块循环 (复用 8KiB readBuf & 4KiB outBuf)
        UP-->>GW: Body.Read(readBuf)
        Note over GW: SseDecoder -> StreamReader -> IR Events<br/>旁路 StreamResponseAssembler 累积 & StreamWriter 合并帧
        GW-->>Client: w.Write(outBuf) + rc.Flush() (首帧记录 ttft_ms)
    end
    GW->>RD: [7] 按真实/部分兜底 Usage 执行 hold_settle.lua (或上游失败走 hold_release.lua)
    GW->>BG: 发布 BillingSettlementEvent (失败落本地 WAL)
    GW->>BG: [8] 投递响应元数据微块归档 -> 双指针发 Kafka hyperllm.usage.v1
```

### 1.2 关键边界防护要求

1. **请求体上限拦截**：必须使用 `http.MaxBytesReader(w, r.Body, cfg.MaxRequestBodyBytes)`（默认 `2 MiB`）包裹请求体；超限时捕获 `*http.MaxBytesError`，按当前入站协议的原生错误 JSON 格式返回 `HTTP 413`。
2. **双认证头提取（`ExtractAPIKey`）**：
   - 优先检查 `Authorization` 头（不区分大小写匹配 `Bearer ` 前缀，去除首尾空白）；
   - 若为空，再检查 `x-api-key` 头（兼容 Anthropic 官方 SDK 默认行为）；
   - 校验提取出的明文以 `"sk-"` 开头且长度合理，否则直接返回 `401 unauthenticated`（不查 Redis）。
3. **鉴权防击穿与全状态校验**：
   - 计算 SHA-256 查 Redis `hyperllm:{env}:auth:key:{sha256_hex}`；
   - 未命中时通过 `singleflight.Group.Do(hash, ...)` 合并同一 Key 的并发回源查询，一次性在 PG `JOIN` 查出 `api_key`、`project`、`workspace`、`wallet` 四表状态并写入 Redis（TTL `5m`）；
   - 必须同时满足：`api_key.status == "active"`、`(expires_at == nil || expires_at.After(now))`、`project.status == "active"`、`workspace.status == "active"`、`wallet.status == "active"`。

---

## 2. 无锁内存配置快照与秒级热更新（`internal/gateway/snapshot`）

数据面在请求转发过程中**严禁查询 PostgreSQL 目录/路由/价格表**，全部读取预编译的内存只读快照。

### 2.1 预索引快照结构设计

在构建快照阶段提前完成所有关联组装、排序、价格决议与供应商凭据预解密，使在线选路降为纯内存数组扫描：

```go
type GatewaySnapshot struct {
    LoadedAt time.Time
    // key: downstream_model.name (如 "claude-sonnet-4-5")
    ModelsByName map[string]*DownstreamModelView
}

type DownstreamModelView struct {
    ID              uuid.UUID
    Name            string
    RoutingStrategy domain.RoutingStrategy
    Capabilities    protocol.CapabilitySet
    Price           domain.PriceVersion // 当前时间点已生效的对外销售价 (scope=downstream)
    // 已预先按 Priority 升序分好桶的活跃候选路由
    PriorityBuckets []PriorityBucket
}

type PriorityBucket struct {
    Priority int
    Routes   []*CandidateRoute
}

type CandidateRoute struct {
    RouteID          uuid.UUID
    Priority         int
    Weight           int
    MaxConcurrency   int // 0 表示不限制并发
    UpstreamModel    string
    UpstreamProtocol protocol.Protocol
    EffectiveCaps    protocol.CapabilitySet
    ProviderID       uuid.UUID
    BaseURL          string // 已规范化去尾 "/" 且包含版本路径 (如 https://api.openai.com/v1)
    AuthHeaderName   string // "Authorization" 或 "x-api-key" (无凭据时为空)
    AuthHeaderValue  string // 预解密生成的 "Bearer ..." 或明文 Key
    ProviderCost     *domain.PriceVersion // 可选：当前生效的渠道成本价 (scope=provider)
}
```

### 2.2 空库冷启动与 Redis Pub/Sub + 定时热更新机制

1. **空库安全启动**：启动时若数据库中尚无任何活跃的 `downstream_model`，正常构建空的 `GatewaySnapshot`（`ModelsByName` 为空 Map）并通过就绪检查；此时数据面请求返回 `404 model not found`。
2. **`atomic.Pointer[GatewaySnapshot]` 无锁切换**：网关通过 `store.Current()`（底层 `ptr.Load()`）零锁获取当前快照指针；正在执行中的请求安全持有旧快照直至请求结束，新请求立即看到新快照。
3. **唯一实时通道 + 定时重算兜底**：
   - **实时广播**：后台单协程订阅 Redis Pub/Sub 频道 `hyperllm:{env}:config:reload`，收到通知后做 `200ms` 合并去抖动（Debounce），从 PostgreSQL 重新加载并原子替换快照指针；
   - **定时兜底与未来定时价格自动生效**：每 `30s` 触发一次后台重构建——即使在无人工写操作或 Pub/Sub 瞬断情况下，也能确保预设了未来 `effective_at` 时间点的 `price_version` 在到点后自动切换生效。
   - 若某次后台刷新因数据库瞬断失败，记录 `ERROR` 日志与告警指标，**保留当前内存有效快照继续服务**。

---

## 3. 五策略智能路由调度器（`internal/gateway/router`）

### 3.1 候选过滤流水线

给定 `(snap, modelName, reqFeatures, stickySeed, excludedRouteIDs)`：
1. 查找 `model := snap.ModelsByName[modelName]`，不存在或未配置生效对外价格 `Price` 时返回 `404 not_found`；
2. 按 `PriorityBuckets` 从高优先级（`Priority` 数值最小）到低优先级依次筛选桶内满足以下全部条件的 `CandidateRoute`：
   - `Weight > 0`；
   - 不在本次重试已失败的 `excludedRouteIDs` 中；
   - `EffectiveCaps.ContainsAll(reqFeatures)`（目标协议及模型支持本次请求用到的全部特性，如 `THINKING`、`FILE`、`TOOL_CALL`、`STATE_PREVIOUS_RESPONSE_ID`）；
   - `RouteHealth.Allow(route.RouteID)` 返回允许（未熔断或抢到半开探测名额）。

### 3.2 五种路由策略具体实现算法

在同一优先级桶的可选候选集 `candidates` 内，按 `model.RoutingStrategy` 选择目标路由，并调用 `RouteConcurrency.TryAcquire(route)` 获取并发令牌（若并发已满则从当前候选列表剔除并重试同桶剩余候选；当前桶全部不可用则进入下一优先级桶）：

1. **`priority_weighted`（默认：优先级分桶 + 加权随机）**：
   - 计算当前剩余候选的权重和 `W = sum(c.Weight)`，生成随机数 `r = rand.IntN(W)`，线性扫描扣减 `c.Weight` 命中节点。
2. **`least_inflight`（最小归一化在途负载）**：
   - 计算每个候选的当前在途请求数 `inflight := concurrency.InFlight(c.RouteID)`；
   - 比较归一化负载比 `float64(inflight) / float64(c.Weight)`，选取比值最小的候选（比值相同时随机决胜，防止多请求同时打向同一空载节点）。
3. **`least_latency`（EWMA 最低首字延迟）**：
   - `RouteMetrics` 为每条路由维护无锁指数移动平均延迟 `ewmaTtftMicros atomic.Int64`：每次请求拿到首包（或非流式响应）更新 `newEWMA = (oldEWMA*4 + sampleMicros) / 5`（$\alpha = 0.2$）；
   - 尚无历史样本的冷路由赋予高探索优先级（或桶内最小 EWMA 基准值）；在桶内用 **Power-of-Two-Choices（随机抽 2 个比较 EWMA 取更优者，候选 `<=2` 时直接取最小）**，兼顾低延迟偏好与负载均衡稳定性。
4. **`cost_first`（供应商渠道成本优先）**：
   - 对桶内每个候选，若有生效的 `ProviderCost`，用当前预估 `TokenUsage` 调用 `domain.CalculateCost(*c.ProviderCost, estUsage)` 计算本单预估渠道成本（无 `ProviderCost` 的路由排在有明确成本的路由之后）；
   - 优先选择渠道成本最低的候选；同成本的多个候选按 `Weight` 加权随机打散。
5. **`sticky_cache`（会话/前缀一致性粘性路由）**：
   - 提取粘性种子 `stickySeed`：对 `workspace_id || model_name || 请求首条 System 指令与首条 User 消息前 4096 字节` 计算 64 位哈希；
   - 在桶内采用 **加权 Rendezvous Hashing（HRW）**：对每个候选计算得分 `score(c) = float64(c.Weight) / -math.Log(unitHash(stickySeed, c.RouteID))`，选取得分最高者。同一租户的连续多轮长上下文对话会稳定落到同一上游渠道以最大化 Prompt Cache 命中率；当该渠道满载或熔断时自动平滑漂移至得分第二的渠道。

---

## 4. 并发限流与三态被动熔断器（`internal/gateway/router`）

### 4.1 无锁并发令牌（`RouteConcurrency`）

- 维护 `counters sync.Map`（键 `uuid.UUID`，值 `*atomic.Int32`）：
  - `InFlight` 计数对所有路由始终原子维护（供 `least_inflight` 策略与 Prometheus 指标读取）；
  - 当 `route.MaxConcurrency > 0` 时，`TryAcquire` 使用 CAS 循环：若 `cur >= int32(route.MaxConcurrency)` 返回 `false`，否则 `CompareAndSwap(cur, cur+1)`；
  - 无论请求成功、报错、重试切换还是客户端取消，**必须通过确保只执行一次的 `sync.Once` / 状态标志调用 `Release(routeID)`** 防止令牌泄漏。

### 4.2 三态被动熔断器（`RouteHealth`）

克服朴素超时自动全放行引发的恢复期“惊群雪崩”，每条路由实现严格三态转换：

```mermaid
stateDiagram-v2
    [*] --> Closed
    Closed --> Open : 连续可重试上游错误 >= 3 次
    Open --> HalfOpen : 冷却满 30s 且首个请求 CAS 抢占探测权成功
    Open --> Open : 冷却未满 30s 或半开探测进行中 (拒绝其他流量)
    HalfOpen --> Closed : 探测请求成功 (清零失败计数)
    HalfOpen --> Open : 探测请求失败 (重新计时 30s 冷却)
```

- **哪些错误计入路由健康失败**：网络建连拒绝/重置、TLS 握手失败、响应头超时、流式读僵死超时、上游返回 HTTP `500 / 502 / 503 / 504 / 529`。
- **哪些错误不计入路由熔断**：上游返回 `400 / 401 / 403 / 404 / 422` 等客户端参数或语义错误，以及下游客户端自身主动断开连接（`context.Canceled`）。

---

## 5. 故障转移重试、连接池与流式超时/断连计费（`internal/gateway/upstream`）

### 5.1 首包前无感故障转移（Pre-Header Failover）

- 配置 `HYPERLLM_MAX_UPSTREAM_ATTEMPTS`（默认 `3`）。
- **统一重试边界**：无论是 `stream: false` 还是 `stream: true`，只要**尚未向客户端 `http.ResponseWriter` 写入响应状态码**，且上游错误属于 `Retryable`（建连/超时/429/5xx）：
  1. 调用 `RouteHealth.RecordFailure(selected.RouteID)` 与 `RouteConcurrency.Release(selected.RouteID)`；
  2. 将 `selected.RouteID` 加入 `excluded` 集合，重新调用 `RouteSelector.Select` 挑选下一可用路由；
  3. **直接复用已冻结的同一笔 Redis `Hold`**；若新路由协议与上次不同，基于仍保留的 `req` 重新序列化出站请求（同协议可直接复用已序列化缓冲）并发往新上游；
  4. 若无更多候选路由或达到最大尝试次数，调用 `BillingService.ReleaseHold` 全额解冻预扣款，并按入站协议格式向客户端返回错误响应。

### 5.2 已提交流式响应后的异常与客户端主动断连计费规则

一旦上游返回 `200 OK` 且网关已向客户端刷出 `200 text/event-stream` 响应头，不再重试；按中断原因严格区分计费行为：

| 中断场景 | `outcome` | 计费处理策略 |
|---|---|---|
| **上游网络断连、协议错误、SSE Error 终态或流式空闲超时** | `error` / `timeout` | 向客户端写出目标协议标准 SSE Error 事件；调用 `BillingService.ReleaseHold` 全额退回预扣款 |
| **下游客户端主动断连（`r.Context().Err() == context.Canceled`），且尚未输出任何内容** | `canceled` | 调用 `BillingService.ReleaseHold` 全额退回预扣款 |
| **下游客户端主动断连，且已收到上游部分输出内容** | `canceled` | 防止断连白嫖：以入站预估输入 Token + 已接收输出字符按 `BillingEstimator` 计算兜底实际用量（`usage_source = "estimated_partial"`），调用 `hold_settle.lua` 并发送 `BillingSettlementEvent` 扣费 |

### 5.3 上游 `http.Transport` 与空闲帧超时规范

针对 `5,000+` 并发长连接 SSE 流，`UpstreamClient` 的 `http.Transport` 必须按如下标准配置：

```go
transport := &http.Transport{
    Proxy: http.ProxyFromEnvironment,
    DialContext: (&net.Dialer{
        Timeout:   5 * time.Second,
        KeepAlive: 30 * time.Second,
    }).DialContext,
    ForceAttemptHTTP2:     false, // HTTP/1.1 连接池在高并发 SSE 下避免单 TCP 连接多路复用队头阻塞
    MaxIdleConns:          8192,
    MaxIdleConnsPerHost:   2048,
    MaxConnsPerHost:       cfg.UpstreamMaxConnsPerHost, // 默认 4096 (HYPERLLM_UPSTREAM_MAX_CONNS_PER_HOST)
    IdleConnTimeout:       90 * time.Second,
    TLSHandshakeTimeout:   5 * time.Second,
    ExpectContinueTimeout: 1 * time.Second,
    ResponseHeaderTimeout: cfg.UpstreamHeaderTimeout,   // 默认 60s (HYPERLLM_UPSTREAM_HEADER_TIMEOUT)
    DisableCompression:    true,                        // 严禁对 SSE 开启自动 gzip 解压缓冲
}
```

- **流式逐帧空闲超时（Idle Read Timeout）**：严禁对整个 `http.Client.Timeout` 设置固定总时长（否则长思考或万字输出流会被中途掐断）。正确做法是使用绑定在请求之上的 `context.WithCancelCause` 配合每次 `resp.Body.Read` 前重置的 `time.Timer`（默认单帧最大静默间隔 `120s`，`HYPERLLM_UPSTREAM_IDLE_READ_TIMEOUT`）：只要上游持续吐出 SSE 数据或心跳，流可任意持续；一旦上游静默卡死超过阈值，触发 Cancel 中断 `Body.Read` 并归类为 `timeout` 错误。
- **下游写出保护**：在每批次调用 `w.Write(outBuf)` + `rc.Flush()` 前，调用 `rc.SetWriteDeadline(time.Now().Add(30 * time.Second))`，防止恶意或掉线的慢速客户端无限阻塞网关协程与连接资源。
