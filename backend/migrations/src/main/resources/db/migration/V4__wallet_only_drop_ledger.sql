ALTER TABLE wallet
    ADD COLUMN balance numeric(20,8) NOT NULL DEFAULT 0,
    ADD COLUMN version bigint NOT NULL DEFAULT 0 CHECK (version >= 0);

UPDATE wallet w
SET balance = wb.balance,
    version = wb.version,
    updated_at = GREATEST(w.updated_at, wb.updated_at)
FROM wallet_balance wb
WHERE wb.wallet_id = w.id;

DROP TABLE ledger;
DROP TABLE wallet_balance;
