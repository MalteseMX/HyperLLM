# Debezium ledger connector

Captures `public.ledger` inserts and publishes them to
`hyperllm.billing.v1`, keyed by `wallet_id` so the worker sees each wallet in
order.

Register against a running Debezium Connect:

```bash
POSTGRES_HOST=localhost \
POSTGRES_PORT=5432 \
POSTGRES_USER=hyperllm \
POSTGRES_PASSWORD=hyperllm \
POSTGRES_DB=hyperllm \
DEBEZIUM_CONNECT_URL=http://localhost:8083 \
./register-connector.sh
```

Inside docker compose use `POSTGRES_HOST=postgres` and
`DEBEZIUM_CONNECT_URL=http://debezium:8083`.

The connector uses `pgoutput`, publication `hyperllm_publication`, and slot
`hyperllm_ledger`. It only includes `public.ledger`.
