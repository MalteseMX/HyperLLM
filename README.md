# HyperLLM

多协议 LLM 网关与计费审计平台：支持 Anthropic Messages、OpenAI Chat Completions、OpenAI Responses 三协议互转，内置认证、计费、路由、归档风控与审计日志。

---

## 压测结果

> 压测环境：Hetzner CPX52（12 vCPU / 24GB，AMD EPYC-Genoa），Debian 13，Linux 6.12，OpenJDK 25。

**单网关严格 4C8G（4 核 / 8G / 0 Swap），全链路开启，跨协议流式转发：**

| 并发流 | 实测 RPS | TTFT p99 | SSE 输出 token/s p01 | 错误 / OOM / Full GC / 归档丢弃 |
|---:|---:|---:|---:|---|
| **5,000** | **872.6** | **536.6ms** | **193.3** | **0 / 0 / 0 / 0** |
| 2,000 | 399.4 | 69.1ms | 198.4 | 0 / 0 / 0 / 0 |
| 1,500 | 299.8 | 54.0ms | 198.4 | 0 / 0 / 0 / 0 |
| 1,000 | 199.8 | 47.9ms | 198.4 | 0 / 0 / 0 / 0 |

- 5000 并发情况下，TTFT p99 保持 **~500ms 量级**，输出速度仍稳定在 **200 tok/s**，全程 **0 Full GC、0 OOM、0 归档丢弃**。
- 此压测环境反映，按 4 核配置线性外推，一台 16C32G 服务器可承载约 **2 万条并发 SSE 流**，仅需 40 台 16C32G 实例即可撑起 OpenRouter 峰值并发。
- 负载模型：Anthropic `/v1/messages` → OpenAI `/v1/chat/completions`，100k input tokens / 1000 output tokens，200 tok/s，归档开启。
- 完整环境与复现步骤见 [`docs/benchmark-guide.md`](docs/benchmark-guide.md)。

---

## 核心功能

- **三协议互转**：Anthropic Messages / OpenAI Chat Completions / OpenAI Responses 请求与流式响应互转，保持消息顺序、工具调用、thinking / reasoning 等语义。
- **多租户与认证**：工作区、项目、API Key、成员与角色、两步验证登录。
- **钱包与计费**：Redis 原子预扣、Kafka 计费事件、Worker 结算入账、价格版本管理。
- **路由与稳定性**：优先级权重路由、并发控制、健康检查与熔断恢复。
- **请求归档**：请求与响应异步压缩归档至 RustFS，支持 ZDR 留存策略与管理员授权查阅。
- **日志与审计**：请求元数据、TTFT、耗时、Token、费用写入 ClickHouse 供检索，操作记录审计留痕。
- **双管理前端**：Admin 管理后台 + Console 租户控制台。

---

## 快速开始

```bash
cp .env.example .env
echo "HYPERLLM_CREDENTIAL_KEY=$(openssl rand -base64 32)" >> .env

docker compose up -d

./backend/mvnw -f backend/pom.xml -pl gateway,worker,admin,console -am install -DskipTests
./backend/mvnw -f backend/pom.xml -pl worker spring-boot:run
./backend/mvnw -f backend/pom.xml -pl gateway spring-boot:run
```

---

## 文档

| 文档 | 内容 |
|---|---|
| [`docs/benchmark-guide.md`](docs/benchmark-guide.md) | 压测部署、调优与复现指南 |
| [`docs/protocol-conversion.md`](docs/protocol-conversion.md) | 协议转换语义与约束 |
| [`docs/backend-configuration.md`](docs/backend-configuration.md) | 后端配置说明 |
| [`docs/frontend-admin.md`](docs/frontend-admin.md) | Admin 前端文档 |
| [`docs/frontend-console.md`](docs/frontend-console.md) | Console 前端文档 |
| [`docs/frontend-guidelines.md`](docs/frontend-guidelines.md) | 前端规范 |
