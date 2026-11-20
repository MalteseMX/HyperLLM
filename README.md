# HyperLLM

HyperLLM 是面向高并发生产场景的**多协议大模型推理网关、实时定点数计费结算与风控归档审计平台**（Go 1.26 + React）。

## 文档导航

全仓库的架构边界、模块依赖、存储 Schema、协议转换语义与控制面 API 契约统一维护在 [`docs/`](docs/README.md)：

- [技术设计指导文档总纲](docs/README.md) — 范围边界、SLA、运行时拓扑、四层架构与模块依赖、统一环境变量契约
- [存储架构与 Schema 实现指南](docs/storage-and-schema.md) — PostgreSQL 18 + `goose` 迁移 + `sqlc` 代码生成、Redis、Kafka、ClickHouse、RustFS/S3
- [安全、认证密码学与多租户 RBAC 实现指南](docs/security-and-auth.md) — PBKDF2、AES-256-GCM、TOTP、恢复码、Admin/Console 权限矩阵与操作审计
- [3×3 跨协议 IR 转换与零分配流式编解码实现指南](docs/protocol-engine.md) — OpenAI Chat / OpenAI Responses / Anthropic Messages 双向无损互转
- [网关数据面、动态快照与智能路由调度实现指南](docs/gateway-and-routing.md) — 8 阶段同步流式管道、无锁快照、5 种路由策略、限流熔断与故障转移
- [实时定点数计费、WAL 容灾、幂等结算与微块归档实现指南](docs/billing-and-archive.md) — $10^{-8}$ 定点运算、Redis Lua、本地 WAL、Worker 幂等入账与微块 Zstd 归档
- [双控制面 API 契约、前端架构与压测实现指南](docs/control-plane-and-frontend.md) — `snake_case` 统一 API 信封、Admin/Console 全量接口清单、React 前端与压测规范

研发流程与贡献规范见 [`AGENTS.md`](AGENTS.md) 与 [`CONTRIBUTING.md`](CONTRIBUTING.md)。

## 后端可执行入口

| 命令 | 说明 |
|---|---|
| `cd backend && go run ./cmd/migrate up` | 执行 PostgreSQL `goose` 数据库迁移 |
| `cd backend && go run ./cmd/gateway` | 启动数据面推理网关（默认 `:8080`） |
| `cd backend && go run ./cmd/admin` | 启动平台运营控制面（默认 `:8081`） |
| `cd backend && go run ./cmd/console` | 启动租户自服务控制面（默认 `:8082`） |
| `cd backend && go run ./cmd/worker` | 启动 Kafka 异步结算与请求日志入库 Worker |

## 常用验证命令

```bash
# 后端 Go
cd backend
go test ./...
go vet ./...
sqlc generate

# 前端 React (pnpm workspace)
cd frontend
pnpm install --frozen-lockfile
pnpm typecheck
pnpm lint
pnpm test
pnpm build
```
