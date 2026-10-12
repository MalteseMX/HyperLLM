# 0006. 预付费钱包、冻结与复式账本

- Status: Accepted
- Date: 2026-10-12

## Context

本期只做预付费，不接入支付系统和发票系统。请求开始前必须确认 Workspace 有足够余额；流式请求可能持续很久，不能等到响应结束才扣费。上游可能失败、客户端可能断开，冻结必须能释放或重试结算。

允许 Workspace 配置小额透支，但超过上限后必须拒绝新请求。

## Decision

1. 每个 Workspace 有一个钱包；v1 每个 Workspace 只使用一种币种，币种一旦产生账本记录不可变更。
2. 请求进入计费冻结阶段时创建 `credit_hold`：
   - `request_id` 唯一，作为幂等键；
   - 记录 Workspace、预估金额、状态、过期时间；
   - 状态至少包含 `OPEN`、`SETTLED`、`RELEASED`、`EXPIRED`。
3. 冻结只占用可用余额，不直接写账本；结算时才生成 `ledger_transaction` 与 `ledger_entry`。
4. 账本使用复式记账：
   - 每个 transaction 的 entries 金额之和为零；
   - 钱包负债、收入、上游成本等账户通过迁移初始化；
   - `ledger_transaction` 带唯一 `request_id`，保证重复结算幂等。
5. Redis Lua 负责原子 reserve / settle / release；PostgreSQL 账本和 hold 记录是最终事实来源。worker 消费结算事件后幂等落库。
6. `usage_record` 记录实际或估算 usage、价格版本、成本、售价和毛利；估算记录必须带 `source=estimated`。
7. 透支规则：
   - Workspace 配置 `overdraft_limit`；
   - 预计可用余额低于负的透支上限时拒绝新请求；
   - 已经建立的流继续，不中途断开；
   - 负余额产生告警和报表。
8. 过期 hold 由 worker 释放；崩溃恢复后按 PostgreSQL 中未结算 hold 重新对账。

## Consequences

- 预估值与最终值可能不同，结算需要支持补扣或释放差额。
- 每个请求至少涉及一次 Redis 原子操作和一次异步结算，链路更长。
- 账本查询需要区分 hold、已结算 usage 和负余额，报表逻辑更复杂。
- 透支允许少量负余额，但必须限制上限并持续告警。

## Alternatives

- **单边流水账**：无法核对余额与收入/成本，拒绝。
- **Redis 作为余额事实来源**：重启和驱逐会丢账，拒绝。
- **响应结束后一次性扣费**：长流会超支，拒绝。
- **完全禁止透支**：与已确认的业务约束不一致，拒绝。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0005-tenancy-id-and-migrations.md`
- `docs/adr/0007-redis-keys-lua-rate-limits.md`
