# 实时定点数计费、WAL 容灾、幂等结算与微块归档实现指南

本文档规定 `backend/internal/domain`（计费核心）、`backend/internal/infra/redis`（Lua 预扣结算）、`backend/internal/service/billing`（计费编排、管理端调账与本地 WAL）、`backend/internal/worker`（事务聚合结算）以及 `backend/internal/infra/archive`（微块级 Zstd 分离归档与 Byte-Range 读取）的精确 Go 实现算法。

---

## 1. $10^{-8}$ 定点金额与 128 位无溢出计费公式

### 1.1 定点单位定义

系统内一切金额与百万 Token 费率均以 `Money`（`int64`）表示，固定缩放因子为 $10^8$（对齐 PostgreSQL `numeric(20,8)` 与 ClickHouse `Decimal(20,8)`）：

```go
package domain

import "math/bits"

type Money int64

const (
    MoneyScale     int64  = 100_000_000 // 1.00000000 = 10^8 最小单位
    perMillionDiv  uint64 = 1_000_000
    perMillionHalf uint64 = 500_000     // 用于 HALF_UP 四舍五入
)

type TokenUsage struct {
    InputTokens      uint64 // 非缓存净输入 Token
    OutputTokens     uint64 // 总输出 Token
    CacheReadTokens  uint64 // 缓存命中读取 Token
    CacheWriteTokens uint64 // 缓存新建写入 Token
}
```

### 1.2 128 位无溢出一次舍入计费算法（`CalculateCost`）

直接使用 `int64 * int64` 计算 `费率(10^-8) × Token数` 在超大请求或高单价下可能溢出 `int64`。必须使用标准库 `math/bits` 在 **128 位无符号整数 `(hi, lo)`** 上累加全部四个未舍入分量，最后统一除以 `1,000,000` 做唯一一次 `HALF_UP` 舍入（**全程 0 堆分配、0 精度损失**）：

```go
func CalculateCost(p PriceVersion, u TokenUsage) Money {
    var sumHi, sumLo uint64
    addComponent := func(ratePerMillion Money, tokens uint64) {
        if ratePerMillion <= 0 || tokens == 0 {
            return
        }
        hi, lo := bits.Mul64(uint64(ratePerMillion), tokens)
        var carry uint64
        sumLo, carry = bits.Add64(sumLo, lo, 0)
        sumHi, _ = bits.Add64(sumHi, hi, carry)
    }

    addComponent(p.InputPerMillion, u.InputTokens)
    addComponent(p.OutputPerMillion, u.OutputTokens)
    addComponent(p.CacheReadPerMillion, u.CacheReadTokens)
    addComponent(p.CacheWritePerMillion, u.CacheWriteTokens)

    // 加上 500,000 实现 HALF_UP 四舍五入后除以 1,000,000
    var carry uint64
    sumLo, carry = bits.Add64(sumLo, perMillionHalf, 0)
    sumHi, _ = bits.Add64(sumHi, 0, carry)

    quotient, _ := bits.Div64(sumHi, sumLo, perMillionDiv)
    return Money(quotient)
}
```

### 1.3 准入判定规则（`CanReserve`）

与 Redis Lua 预扣脚本严格保持同一数学规则：
- 若当前可用余额 `available < 0`：**无条件拒绝一切新预扣**（即使配置了正数的 `system_admission_limit` 也不允许继续透支）；
- 若 `available >= 0`：当且仅当 `available + system_admission_limit >= estimated_cost` 时允许预扣放行。

---

## 2. 64 位 SWAR UTF-8 码点快速预估（`BillingEstimator`）

在请求转发前需要对原始 UTF-8 请求体 `body []byte` 快速估算预扣金额，**禁止将整个 `body` 解码为 `[]rune` 或加载重型分词器**。

### 2.1 SWAR 位运算码点计数

UTF-8 编码中，多字节字符的后续字节（Continuation Byte）满足 `(b & 0xC0) == 0x80`（最高位为 `1`，次高位为 `0`），故 `Unicode 码点数 = 总字节数 - 续字节数`。每次按 8 字节 `uint64` 并行统计：

```go
func CountUTF8CodePoints(b []byte) int {
    n := len(b)
    continuations := 0
    i := 0
    for limit := n &^ 7; i < limit; i += 8 {
        w := binary.LittleEndian.Uint64(b[i : i+8])
        continuations += bits.OnesCount64(w & (^w << 1) & 0x8080808080808080)
    }
    for ; i < n; i++ {
        if (b[i] & 0xC0) == 0x80 {
            continuations++
        }
    }
    return n - continuations
}
```

### 2.2 预扣用量拆分公式

默认配置参数：`CharsPerToken = 4`、`CacheHitRateBps = 9500`（即 `95%` 乐观缓存命中预估，降低超长上下文重复对话的过度冻结比例）、`DefaultOutputTokens = 1000`：
1. `est_total_input = max(1, (code_points + CharsPerToken - 1) / CharsPerToken)`
2. `est_cache_read = min(est_total_input, (est_total_input * CacheHitRateBps + 5000) / 10000)`
3. `est_net_input = est_total_input - est_cache_read`
4. `est_usage = TokenUsage{InputTokens: est_net_input, OutputTokens: DefaultOutputTokens, CacheReadTokens: est_cache_read, CacheWriteTokens: 0}`
5. `est_cost = CalculateCost(selectedRoute.Price, est_usage)`

---

## 3. Redis 实时钱包与 4 个原子 Lua 脚本规范（`internal/infra/redis`）

所有脚本在进程启动时封装为 `redis.NewScript(...)`（优先走 `EVALSHA`，`NOSCRIPT` 自动回退 `EVAL`）。

### 3.1 冷缓存懒加载（`WalletAvailableStore.Ensure`）

当预扣脚本返回 `-1`（代表 Redis 中 `wallet:{workspace_id}:available` 尚未加载或已过期）时：
1. 通过 `singleflight.Group.Do(workspaceID.String(), ...)` 从 PostgreSQL 查询 `wallet.balance`（通过 `sqlc` 转换为 `int64` 最小单位）；
2. 调用 Redis `SET key units NX EX 86400`（**必须用 `NX`**，防止覆盖并发刚写入的最新值）；
3. 重新执行一次 `hold_reserve.lua`。

### 3.2 脚本 1：预扣冻结（`hold_reserve.lua`）

- `KEYS[1]`：`hyperllm:{env}:wallet:{workspace_id}:available`
- `KEYS[2]`：`hyperllm:{env}:hold:{request_id}`
- `ARGV[1]`：`estimated_units`（预估冻结金额整数）
- `ARGV[2]`：`system_limit_units`（系统准入授信额度整数，默认 `0`）
- `ARGV[3]`：`hold_ttl_seconds`（默认 `3600`）
- `ARGV[4]`：`available_ttl_seconds`（默认 `86400`）
- **返回值**：`0` 成功；`-1` 余额键未初始化；`-2` 可用余额为负；`-3` 可用余额不足（`-2` 与 `-3` 网关均映射为 HTTP `402` 余额不足错误）。

```lua
local available = redis.call('GET', KEYS[1])
if not available then
  return -1
end
local avail = tonumber(available)
local estimated = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
if avail < 0 then
  return -2
end
if avail + limit < estimated then
  return -3
end
redis.call('DECRBY', KEYS[1], ARGV[1])
redis.call('EXPIRE', KEYS[1], ARGV[4])
redis.call('SET', KEYS[2], ARGV[1], 'EX', ARGV[3])
return 0
```

### 3.3 脚本 2：多退少补结算（`hold_settle.lua`）

- `KEYS[1]`：`hyperllm:{env}:wallet:{workspace_id}:available`
- `KEYS[2]`：`hyperllm:{env}:hold:{request_id}`
- `ARGV[1]`：`actual_units`（按真实或兜底 Usage 算出的实际扣费整数）
- `ARGV[2]`：`available_ttl_seconds`

```lua
local held = redis.call('GET', KEYS[2])
if not held then
  return 0
end
if redis.call('EXISTS', KEYS[1]) == 1 then
  local delta = tonumber(held) - tonumber(ARGV[1])
  if delta ~= 0 then
    redis.call('INCRBY', KEYS[1], delta)
  end
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end
redis.call('DEL', KEYS[2])
return 0
```

### 3.4 脚本 3：异常/无输出取消全额解冻（`hold_release.lua`）

- `KEYS[1]`：`hyperllm:{env}:wallet:{workspace_id}:available`
- `KEYS[2]`：`hyperllm:{env}:hold:{request_id}`
- `ARGV[1]`：`available_ttl_seconds`

```lua
local held = redis.call('GET', KEYS[2])
if not held then
  return 0
end
if redis.call('EXISTS', KEYS[1]) == 1 then
  redis.call('INCRBY', KEYS[1], held)
  redis.call('EXPIRE', KEYS[1], ARGV[1])
end
redis.call('DEL', KEYS[2])
return 0
```

### 3.5 脚本 4：Admin 管理端强一致幂等调账（`wallet_adjust.lua`）

- `KEYS[1]`：`hyperllm:{env}:wallet:{workspace_id}:available`
- `KEYS[2]`：`hyperllm:{env}:wallet:adj:{adjustment_id}`
- `ARGV[1]`：`signed_delta_units`（充值 `credit` 为正整数，扣款 `debit` 为负整数）
- `ARGV[2]`：`available_ttl_seconds`（`86400`）
- `ARGV[3]`：`idempotency_ttl_seconds`（`300`）

```lua
local ok = redis.call('SET', KEYS[2], '1', 'EX', ARGV[3], 'NX')
if not ok then
  return 0
end
if redis.call('EXISTS', KEYS[1]) == 1 then
  redis.call('INCRBY', KEYS[1], ARGV[1])
  redis.call('EXPIRE', KEYS[1], ARGV[2])
end
return 1
```

> **PG 优先提交一致性约定**：`service/billing.AdjustWallet` 必须遵循 **PostgreSQL 主账优先**：
> 1. 在同一个 PG 事务内：校验 `idempotency_key`（若冲突且已存在则直接返回原 `wallet_adjustment` 记录）、更新 `wallet.balance` 与 `version + 1`、插入 `wallet_adjustment` 流水记录、写入 `audit_log`（`action = "adjust"`）并**提交 PG 事务**；
> 2. PG 事务提交成功后，以 `adjustment.id` 为幂等键调用 `wallet_adjust.lua` 同步更新 Redis（最多重试 3 次）；
> 3. 若 Redis 在 3 次重试后仍失败，尝试 `DEL hyperllm:{env}:wallet:{workspace_id}:available` 强制下次冷加载从 PG 重新校准，并记录 `ERROR` 告警与指标——绝不在 PG 事务提交前修改 Redis，避免 PG 回滚导致 Redis 幽灵加钱。

---

## 4. 本地双文件轮转 WAL 与 Worker 严格幂等入账

### 4.1 网关本地计费 WAL（`internal/service/billing/wal.go`）

当网关向 Kafka `hyperllm.billing.v1` 异步发送 `BillingSettlementEvent` 失败时，绝不允许丢弃账单：
1. **追加刷盘（`Append`）**：加互斥锁，将 `<wallet_id>\t<singleLineJSON>\n` 写入本地磁盘文件 `billing.wal`（位于 `HYPERLLM_BILLING_WAL_DIR`，`os.O_CREATE|os.O_WRONLY|os.O_APPEND`），立即调用 `file.Sync()` 确保落盘，并递增原子计数器 `pendingCount`。
2. **无阻塞双文件轮转重放（`ReplayLoop`，每 `5s` 触发）**：
   - 若不存在 `billing.wal.draining` 且 `billing.wal` 大小 `> 0`，在短锁内关闭当前文件句柄并执行 `os.Rename("billing.wal", "billing.wal.draining")`（随后释放锁，新的故障写入自动创建新 `billing.wal`，**与重放 I/O 零锁竞争**）；
   - 按行顺序读取 `.draining` 并同步发送至 Kafka（单条超时 `10s`）；
   - 若全部成功则 `os.Remove("billing.wal.draining")`；若中途在索引 `k` 失败则将剩余未发条目写入 `.draining.tmp`、`Sync()` 并原子 `Rename` 覆盖 `.draining`，扣减已成功发送的 `pendingCount`。
3. **背压准入保护**：进程启动时统计已有 `.wal` 与 `.draining` 总行数恢复 `pendingCount`；当 `pendingCount.Load() >= cfg.BillingWALMaxPending`（默认 `10,000`）时，`BillingService.Reserve` 直接拒绝新请求（返回 `503/529 overloaded`）。

### 4.2 Worker 水位表事务聚合入账（严格 Exactly-Once）

`worker` 消费 `hyperllm.billing.v1`（单批最多 `2,000` 条或最长攒批 `500ms`），通过**「内存钱包净额合并 + 同事务 Offset 水位表」**兼顾每秒数万笔吞吐与严格 Exactly-Once 幂等：

1. 将本批拉取的 Kafka 记录按 `Partition` 分组；
2. 通过 `infra/postgres.TxManager` 开启 PostgreSQL 事务并绑定 `sqlc` 事务查询器 `qtx := queries.WithTx(tx)`；
3. 调用 `sqlc` 生成的 `qtx.LockBillingOffsetCheckpoints(ctx, ...)`（底层 `FOR UPDATE` 行锁）读取本次涉及的所有 `partition` 当前已入账的 `last_offset`；
4. 遍历记录：
   - **幂等过滤**：若 `rec.Offset <= lastOffset[rec.Partition]`，说明该记录在先前的崩溃窗口内已入账，直接跳过；
   - 更新 `newMaxOffset[rec.Partition] = max(newMaxOffset[rec.Partition], rec.Offset)`；
   - 解析 `BillingSettlementEvent`，若 `Amount > 0`，累加净扣减额 `deltas[event.WalletID] -= event.Amount`；
5. **死锁预防排序**：提取所有 `delta != 0` 的 `WalletID`，按 UUID 字节字典序升序排列，组装 `[]sqlcdb.ApplyWalletBalanceDeltasParams`；
6. 调用 `sqlc` `:batchexec` 生成的流水线批处理方法（全程零手写 SQL）：
   - `qtx.ApplyWalletBalanceDeltas(ctx, walletParams)`（批量执行 `pgx.Batch` 钱包余额与 `version + 1` 更新并校验每条 `Exec` 错误）；
   - `qtx.UpsertBillingOffsetCheckpoints(ctx, checkpointParams)`（批量推进各分区 `last_offset` 水位）；
7. 执行 `tx.Commit(ctx)`，事务提交成功后调用 Kafka 客户端提交该批 Offset。

---

## 5. 微块级 Zstd 分离归档与二级 Byte-Range 读取（`internal/infra/archive`）

### 5.1 为什么解耦「请求体」与「响应元数据」两次归档

在 5,000 并发 SSE 长连接下，单条入站请求体可达数百 KiB 至 2 MiB，而单条流持续数秒至数十秒。通过**两次独立异步归档**将请求体内存驻留时间从“整个流时长”压缩至“拿到上游 200 响应头后 $\le 50\text{ ms}$”：
1. **第一次归档（请求体原文）**：网关收到上游 `200 OK` 响应头（确认不再首包前重试）后，先执行轻量的前置风控判定 `RiskDetector.EvaluateRequest(reqMeta, rawBody)` 确定请求体归档层，再立即把原始入站 `rawBody []byte` 提交给 `Archiver.ArchiveRequestBody(reqTier, rawBody)` 并置 `req = nil, rawBody = nil`；写协程在 $\le 50\text{ ms}$ 内将其拷入连续压缩缓冲并断开切片引用。
2. **第二次归档（流式重组响应与元数据）**：流进行期间由 `StreamResponseAssembler` 旁路接收 `protocol.StreamEvent`，累积拼接助手 `text`、`thinking`、`tool_calls`（每个 `id, name, arguments`）与 `finish_reason`/`error`（总字符硬上限 `4 MiB`，超出截断保护）；流结束时执行后置风控判定 `RiskDetector.EvaluateResponse(reqMeta, resp)`，构造全 `snake_case` 的 `RequestArchivePayload`（此时 `request_body` 字段置空）提交 `Archiver.ArchiveMetadata(metaTier, payload)`。
3. 当两次归档的 `ArchivePointer` 均返回（或归档关闭/超预算降级返回 `nil`）后，网关构造不含任何正文的 `RequestLogEvent` 发往 Kafka `hyperllm.usage.v1`。

`RequestArchivePayload` JSON 契约（全 `snake_case`）：

```json
{
  "request_id": "0195f3e0-...",
  "inbound_protocol": "anthropic_messages",
  "upstream_protocol": "openai_chat",
  "model": "claude-sonnet-4-5",
  "request_body": null,
  "request_body_expired": false,
  "response": {
    "text": "...",
    "thinking": "...",
    "tool_calls": [
      {"id": "call_1", "name": "get_weather", "arguments": "{\"city\":\"Shanghai\"}"}
    ],
    "finish_reason": "stop",
    "truncated": false,
    "error": null
  }
}
```

### 5.2 `SegmentArchiveBundler` 微块打包引擎实现细节

为 `standard`、`zdr`、`zdr_flagged` 三个保留层级分别实例化一个独立的 `SegmentArchiveBundler`：

```mermaid
flowchart LR
    Caller["网关协程<br/>Submit([]byte)"] -->|"1. CAS 预占 queuedBytes <= 64MiB"| Ch["ingressChan"]
    Ch --> Writer["单写协程 (每 Tier 1 个)<br/>攒批 <= 2MiB 或 <= 50ms"]
    Writer -->|"2. 拷入 rawScratch<br/>立即释放输入切片 & 归还预算"| Zstd["复用 zstd.Encoder (Level 1)<br/>压缩为单个 Zstd 微块"]
    Zstd -->|"3. 写入本地 NVMe .part<br/>回填 6 元组 ArchivePointer"| Spool[("{date}__{node}__{uuid}.part<br/>(满 100MiB 或 30s 轮转 .ready)")]
    Spool -->|"4. Rename .ready"| Uploader["单上传协程<br/>aws-sdk-go-v2 PutObject 上传 RustFS"]
    Uploader -->|"5. 上传成功删除本地 .ready"| S3[("RustFS / S3<br/>{tier}/dt=.../*.seg")]
```

1. **硬内存预算背压（`MaxQueuedBytes = 64 MiB`）**：
   - 入口通过 `atomic.Int64` CAS 检查 `cur + len(data) <= MaxQueuedBytes`；若超限则**不阻塞请求协程**，直接递增 `dropped_count` 指标并返回空指针。
2. **微块帧格式与压缩器复用**：
   - 每个 Bundler 的写协程独占一个 `*zstd.Encoder`（`zstd.WithEncoderLevel(zstd.SpeedFastest)`、`zstd.WithZeroFrames(false)`）；
   - 将批次内 `K` 条记录紧密拼接到 `rawScratch[0:batchLen]`，记录每条在解压块内的 `(recordOffset[i], recordLength[i])`；
   - 调用 `compScratch = encoder.EncodeAll(rawScratch[:batchLen], compScratch[:0])`（`EncodeAll` 自动在 Zstd Frame Header 中写入精确的未压缩 `Frame_Content_Size`，供读取端安全预分配解压数组）；
   - 记录当前活跃 `.part` 文件偏移 `blockOffset := activeOffset`，写入 `compScratch`（长度 `compressedLen`），推进 `activeOffset += int64(compressedLen)`；
   - 为批次内每条记录回填完整的指针：
     ```go
     ArchivePointer{
         Bucket:       bucket,
         Key:          activeObjectKey, // 如 "zdr/dt=2026-12-30/gateway-1-0195f3.seg"
         Offset:       blockOffset,
         Length:       len(compScratch),
         RecordOffset: recordOffsets[i],
         RecordLength: recordLengths[i],
     }
     ```
3. **本地段轮转、崩溃恢复与优雅停机**：
   - 本地暂存文件名编码：`{YYYY-MM-DD}__{sanitizedNodeID}__{segmentUUID}.part`（可纯由文件名无损反推出目标 S3 Key）；
   - 当 `activeOffset >= 100 MiB` 或距该段打开已满 `30s` 时，`Flush` 并关闭 `.part` 文件，原子 `os.Rename` 为同名 `.ready` 文件并投递给上传协程；
   - **启动恢复与定时重试**：进程启动时扫描暂存目录，删除 `0` 字节残片，将非空遗留 `.part` 统一重命名为 `.ready` 并投递上传；运行期每 `15s` 扫描一次滞留 `.ready` 文件重试上传；
   - **优雅停机（`Close`）**：关闭入口、排空写协程队列、强制封口当前活跃 `.part` 为 `.ready`，并等待所有 `.ready` 上传完成（受停机 Context 超时保护）。

### 5.3 二级 Byte-Range 随机读取与同块合并（`ReadPayload`）

Admin 专属服务 `service/payload` 调用 `archive.Reader.ReadPayload(ctx, reqPtr, metaPtr)` 还原请求与响应：
1. 根据 `metaPtr` 发起 S3 `GetObject`（设置请求头 `Range: bytes={Offset}-{Offset+Length-1}`），仅拉取该压缩微块字节；若 `metaPtr` 对象已过期（S3 `NoSuchKey` / `404`），返回领域错误 `domain.ErrNotFound`；
2. 读取 Zstd Frame Header 中的原始大小（校验 `0 < contentSize <= 64 MiB` 防范畸形压缩炸弹），用复用的 `*zstd.Decoder` 解压出 `metaBlock`，切出 `metaBlock[metaPtr.RecordOffset : metaPtr.RecordOffset+metaPtr.RecordLength]` 反序列化为 `RequestArchivePayload`；
3. 若 `reqPtr != nil`：
   - **同块零额外网络请求优化**：若 `reqPtr.SameBlock(metaPtr)`（桶、Key、微块 Offset 与 Length 完全相同，常见于非流式快请求），直接复用内存中的 `metaBlock`；否则对 `reqPtr` 再发起一次 S3 `Range` 请求并解压出 `reqBlock`；
   - **ZDR 分层过期宽容**：若响应后置风控升级为 `zdr_flagged`（30 天）但请求体落入 `zdr`（7 天），在第 8~30 天拉取 `reqPtr` 时 S3 会返回 `NoSuchKey`（`404`）——此时**不得整条报错 503**，而是置 `payload.RequestBody = nil` 且 `payload.RequestBodyExpired = true`，完整返回仍在保留期内的响应元数据；
   - 正常命中时，切出 `string(reqBlock[reqPtr.RecordOffset : reqPtr.RecordOffset+reqPtr.RecordLength])` 填入 `payload.RequestBody` 返回。

### 5.4 两阶段在线风控标记接口（`RiskDetector`）

为消除 ZDR 7 天请求体与 30 天风控元数据的生命周期撕裂并保持流式零内存滞留，网关定义两阶段风控判定接口：

```go
type RiskDetector interface {
    // EvaluateRequest 在投递请求体归档前执行亚毫秒级同步前置判定；命中则请求体与响应均直接进入 zdr_flagged (30天)。
    EvaluateRequest(reqMeta RequestMeta, rawBody []byte) (flagged bool)
    // EvaluateResponse 在流结束后对重组响应执行后置判定；默认实现返回 false。
    EvaluateResponse(reqMeta RequestMeta, resp *ArchivedResponse) (flagged bool)
}
```

当工作区 `zdr_enabled == true` 且任一阶段返回 `true` 时，ClickHouse `request_log` 中标记 `risk_flagged = true` 且 `retention_tier = "zdr_flagged"`。
