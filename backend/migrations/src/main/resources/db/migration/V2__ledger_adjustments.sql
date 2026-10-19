ALTER TABLE ledger
    ADD COLUMN kind text NOT NULL DEFAULT 'request',
    ADD COLUMN direction text NOT NULL DEFAULT 'debit';

ALTER TABLE ledger
    ALTER COLUMN price_version_id DROP NOT NULL;

ALTER TABLE ledger
    ADD CONSTRAINT ledger_kind_check CHECK (kind IN ('request', 'adjustment')),
    ADD CONSTRAINT ledger_direction_check CHECK (direction IN ('credit', 'debit')),
    ADD CONSTRAINT ledger_shape_check CHECK (
        (kind = 'request' AND direction = 'debit' AND price_version_id IS NOT NULL)
        OR
        (kind = 'adjustment' AND price_version_id IS NULL)
    );
