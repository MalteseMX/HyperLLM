# HyperLLM 后端开发 TODO

> 最后更新：2026-10-12
>
> 本文档只覆盖后端。前端、benchmark、fuzz、支付/发票系统不在本期范围。

## 已定约束

- 所有入站/出站协议统一走 **Canonical IR**。同协议也必须走 IR；本期不实现字节级透传，后续再加快路径。
- 网关使用 **Spring WebFlux + Reactor Netty（NIO event loop）**：
  - 不手写 Netty handler / codec / 路由；
  - 不使用虚拟线程；
  - 不使用 io_uring transport；
  - 使用 Spring Boot 4.1；
  - 不在 event loop 上执行阻塞调用。
- 后端技术栈：**PostgreSQL + Redis + Debezium + Kafka**。
- 计费使用**系统级准入额度**；预占与实际结算的差额允许产生小额负余额，余额为负后拒绝新预占。
- 网关只识别 IR 定义的字段和能力；未知字段、不支持的特性必须明确报错，不静默丢弃。
- 数据面按 10,000 并发 SSE 的目标设计；压测器开发和验收不在本 TODO 范围。

## 非范围

- 前端 Admin Console / Workspace Console。
- benchmark 压测器。
- fuzz 测试开发。
- 支付网关、发票、税务。
- 模型托管、训练、微调。
- 多地域、多活部署。

---

## A. 工程基线

- [x] 固定 JDK、Spring Boot 4.1、Reactor Netty、Jackson、Lettuce、Kafka Client 版本
- [x] 网关模块引入 Spring WebFlux + Reactor Netty + Jackson + Lettuce + Kafka Client；不手写 Netty 层
- [x] 确认 Spring Boot 版本：统一固定 4.1.x；网关使用 WebFlux
- [x] 明确模块依赖方向：`common ← domain ← protocol ← gateway`；admin/console/worker 依赖 domain
- [x] 不建立 CI；以本地 `./mvnw verify` 作为编译、单测、集成测试和迁移校验入口
- [x] 明确 gateway 只通过 persistence 的 `LedgerRepository` 追加账本；配置走内存快照，Redis/Kafka 走异步客户端
- [x] 建立 `docs/adr/` 并记录关键决策（IR-first、WebFlux-on-Reactor-Netty、事件链路、系统准入策略）

## B. IR 与协议转换

- [x] 定义 `ir-v1`：请求、消息、内容块、工具、流事件、usage、错误、结束原因
- [x] 定义 IR v1 支持的字段与内容类型：text、image、file、tool_call、tool_result、thinking、refusal
- [x] 实现严格字段白名单：未知字段默认拒绝；vendor extension 走显式白名单
- [x] 建立能力注册表：协议 × 上游模型 × 支持字段/特性
- [x] 实现 Anthropic Messages reader / writer
- [x] 实现 OpenAI Chat reader / writer
- [x] 实现 OpenAI Responses reader / writer
- [x] 实现 SSE codec：
  - [x] `event:` / `data:` 分帧
  - [x] `[DONE]` / `message_stop` / `response.completed` 结束语义
  - [x] 心跳与注释帧
  - [x] UTF-8 跨包解码
- [x] 实现工具调用、工具结果、工具参数增量 JSON 的跨协议映射
- [x] 实现 usage 归一化；上游无 usage 时估算并标记 `source=estimated`
- [x] 实现 finish reason / error 映射
- [x] 实现响应中的 message/response/item ID 生成与 `model` 回写
- [x] 明确 Anthropic `max_tokens` 缺失时的默认补全规则
- [x] 明确各模型对 `temperature` / `top_p` / `tool_choice` 等参数的差异，按能力裁剪或拒绝
- [x] 明确 Responses 有状态字段的支持范围：`previous_response_id`、`store`、`background`
- [x] 明确 Responses 托管工具的支持范围：web search、file search、computer use、code interpreter 等
- [x] Chat 上游强制 `stream_options.include_usage=true`；下游未请求 usage 时剥离 usage 事件
- [x] 建立 3×3 协议转换矩阵的 golden fixtures
- [ ] 后续（不在本期）：同协议字节透传快路径

## C. 数据与事件

- [x] Flyway 迁移：账户、Workspace、成员、Project、API Key
- [x] Flyway 迁移：Provider、ProviderModel、ModelGroup、DownstreamModel、Route、PriceVersion
- [x] Flyway 迁移：Wallet、WalletBalance、LedgerEntry（单一 `ledger` 表）、AuditLog
- [x] 早期不分区；`ledger(wallet_id, seq)`、`ledger(created_at)` 索引
- [ ] 设计 Redis key 与 Lua 脚本：
  - [ ] API Key 缓存
  - [ ] 多级限流
  - [ ] 钱包冻结 / 结算
  - [ ] 配置快照
- [ ] 定义 Kafka topics：usage、billing、config、audit、health
- [ ] 定义事件 schema 与版本兼容策略
- [ ] 配置 Debezium PostgreSQL connector：捕获 `ledger` 插入并发布到 Kafka `hyperllm.billing.v1`
- [ ] 确认 Debezium 只服务控制面/异步链路，不进入请求关键路径
- [ ] 设计配置快照结构、版本号与原子切换
- [ ] 制定 Redis AOF / 恢复策略与 hold 重建方案

## D. Gateway（Spring WebFlux + Reactor Netty）

- [ ] WebFlux / Reactor Netty server：NIO transport、TLS（可选）、keep-alive
- [ ] 请求体大小、header 大小、SSE 单事件大小限制
- [ ] WebFlux SSE 响应：`Flux<ServerSentEvent>` 或 DataBuffer 写出、flush 策略、`TCP_NODELAY`、禁用 gzip
- [ ] Reactor 背压与慢客户端 watchdog：写阻塞时不无界排队，超时断开
- [ ] 心跳：空闲时写 `: keepalive` 或协议对应 ping
- [ ] 鉴权 handler：Bearer / `x-api-key` → Project / Workspace
- [ ] API Key 本地缓存 + Redis 异步校验
- [ ] 限流 handler：Key / Project / Workspace / ModelGroup / Provider 的 RPM、TPM、并发
- [ ] 路由解析与能力过滤 handler
- [ ] 计费冻结 handler：Redis Lua 异步执行
- [ ] 上游 WebClient / Reactor Netty client：每 Provider 连接池、HTTP/1.1 流式、TLS、代理、DNS 缓存
- [ ] 上游超时分层：连接、TTFT、流空闲、总时长
- [ ] IR pipeline：入站 reader → IR → 上游 writer；上游 reader → IR → 下游 writer
- [ ] 客户端断开时取消上游请求
- [ ] 上游首字节前失败时切换 Route 重试；首字节后不透明重试
- [ ] usage 事件异步写 Kafka；定义 Kafka 发送失败时的降级/本地缓冲策略
- [ ] 配置快照热加载
- [ ] 优雅停机：停止接新流、drain、超时关闭
- [ ] 请求 ID、错误映射、结构化日志

## E. 路由

- [ ] Provider / ProviderModel / ModelGroup / DownstreamModel / Route 的领域模型与配置校验
- [ ] 候选过滤：能力、健康、限流、协议转换支持、价格存在
- [ ] 调度策略：
  - [ ] priority + weighted
  - [ ] least-inflight
  - [ ] least-latency
  - [ ] cost-first
  - [ ] sticky-cache
- [ ] 熔断器 / 半开探测 / bulkhead
- [ ] Provider 与 Key 的上游容量限制
- [ ] 路由决策日志与指标
- [ ] 无可用 Route 时返回明确错误（400/503）并列出缺失能力

## F. 计费

- [ ] Workspace 钱包 + Project 预算
- [ ] 价格版本：成本价（ProviderModel）、售价（DownstreamModel）
- [ ] 冻结 / 结算 / 释放状态机
- [ ] Redis Lua 原子 reserve；`request_id` 幂等
- [ ] 系统级准入额度：
  - [ ] `available + system_limit >= estimated_cost`；普通用户 `system_limit = 0`
  - [ ] 负余额告警
  - [ ] 超过额度拒绝新请求，已有流继续
- [ ] 单一 append-only `ledger` 表；worker 幂等批量扣费
- [ ] `ledger` 记录 `usage_source`、`held_amount`、`amount`
- [ ] 管理员手工充值 / 调整 + 审计
- [ ] hold 过期、崩溃恢复、日对账
- [ ] 负余额 / 准入拒绝报表
- [ ] billing 事件写 Kafka

## G. 控制面后端

- [ ] Admin API：账户、Workspace、Provider、ProviderModel、ModelGroup、Route、定价、审计、充值
- [ ] Console API：当前用户、Workspace、成员、Project、API Key、用量、钱包、限额
- [ ] 认证与 RBAC：平台管理员 / Workspace 角色 / Project 角色
- [ ] API Key 创建、撤销、哈希存储、只展示一次
- [ ] Provider 凭证 AES-GCM 加密与轮换
- [ ] OpenAPI 文档
- [ ] 审计日志：操作者、动作、对象、前后值、IP

## H. Worker / CDC

- [ ] Kafka consumer：usage 聚合、billing 结算、config 快照、health、audit
- [ ] Debezium `ledger` 变更消费
- [ ] 所有消费者幂等（at-least-once + 去重）
- [ ] 配置快照 builder → Redis
- [ ] Provider 主动健康探测
- [ ] 定时任务：hold 过期、对账、用量聚合、负余额扫描
- [ ] worker 批量扣费与对账；早期不建 `usage_rollup` 分区表

## I. 观测与安全

- [ ] Prometheus 指标：活跃流、TTFT、事件吞吐、上游错误、路由切换、hold/结算失败、event loop 队列
- [ ] OpenTelemetry trace
- [ ] JSON 结构化日志；默认不记录 prompt / response 正文
- [ ] SSRF 防护：Provider URL 校验、私网/元数据地址拒绝、重定向校验
- [ ] 租户隔离与越权测试
- [ ] TLS、CORS、认证失败限速
- [ ] 健康检查 / readiness

## J. 测试与里程碑

- [ ] IR / Adapter 单测
- [ ] SSE 分帧、UTF-8 边界、工具参数增量单测（非 fuzz）
- [ ] WebFlux / Reactor Netty pipeline 集成测试（StepVerifier / MockWebServer）
- [ ] Testcontainers：PostgreSQL + Redis + Kafka 集成测试
- [ ] Mock 上游契约测试
- [ ] 计费并发 / 幂等 / 崩溃恢复测试
- [ ] 3×3 协议矩阵端到端测试
- [ ] M1：IR + OpenAI Chat 端到端（同协议也走 IR）
- [ ] M2：Anthropic + Responses reader/writer，打通 3×3 转换
- [ ] M3：路由、健康、限流、重试
- [ ] M4：计费、系统准入、账本、对账
- [ ] M5：Admin/Console 后端 + Worker/Debezium/Kafka
- [ ] M6：观测、安全、优雅停机、运维文档
