# 0011. 早期单一账本表与索引

- Status: Accepted
- Date: 2026-10-14

## Context

记账早期不做分区、不拆 transaction/entry、不做按钱包聚合。`ledger` 表会持续追加，但先保证结构简单、worker 能批量消费。

## Decision

1. 只建一张 `ledger` 表，不分区、不拆复式分录。
2. `request_id` 建唯一约束，作为账本幂等键；`id` 使用 UUIDv7 主键，另有 `seq bigserial` 唯一列用于 worker 顺序消费。
3. 早期只建必要索引：
   - `ledger(wallet_id, seq)`：worker 按钱包追赶；
   - `ledger(created_at)`：运维查询和后续清理。
4. `wallet_balance` 单独保存：
   - `wallet_id` 主键；
   - `balance`（允许为负，不加非负约束）；
   - `version`；
   - `last_applied_ledger_seq`，用于幂等扣费。
5. worker 按钱包批量读取/消费 ledger，更新 `wallet_balance` 时只做：
   ```sql
   UPDATE wallet_balance
      SET balance = balance - :amount,
          version = version + 1,
          last_applied_ledger_seq = :ledgerSeq
    WHERE wallet_id = :walletId
      AND last_applied_ledger_seq < :ledgerSeq;
   ```
6. `ledger` 同时记录 `held_amount` 和 `amount`，便于核对预占与实际差额。
7. 不建 usage 明细分区、不建 ledger entry、不建独立 outbox。
8. 当 ledger 表增长或 worker 延迟成为问题时，再引入分区、归档或聚合；本期不做。

## Consequences

- 表结构简单，迁移和排障成本低。
- 单表会持续增长，vacuum 和索引维护成本随时间上升。
- `wallet_balance` 更新是单行热点；早期接受，后续再优化。
- `last_applied_ledger_seq` 只保证按钱包顺序消费；跨钱包不要求顺序。

## Alternatives

- **按月分区 ledger**：早期增加分区维护，暂缓。
- **transaction + entry 复式表**：更严谨但复杂，暂缓。
- **usage_rollup**：早期没有批量聚合，暂缓。
- **Redis 去重**：非持久，拒绝作为账本幂等依据。

## References

- `docs/backend-todo.md` C 部分
- `docs/adr/0006-prepaid-wallet-holds-ledger.md`
- `docs/adr/0009-ledger-debezium-boundary.md`
