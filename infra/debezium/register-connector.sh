#!/bin/sh
set -eu

CONNECT_URL="${DEBEZIUM_CONNECT_URL:-http://localhost:8083}"
CONNECTOR_NAME="${DEBEZIUM_CONNECTOR_NAME:-hyperllm-ledger}"
SCRIPT_DIR="$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)"
CONFIG="$SCRIPT_DIR/ledger-connector.json"

i=0
until curl -fsS "$CONNECT_URL/connectors" >/dev/null 2>&1; do
  i=$((i + 1))
  if [ "$i" -ge 60 ]; then
    echo "debezium connect did not become ready" >&2
    exit 1
  fi
  sleep 2
done

tmp="$(mktemp)"
trap 'rm -f "$tmp"' EXIT
sed \
  -e "s|\${POSTGRES_HOST}|${POSTGRES_HOST:-postgres}|g" \
  -e "s|\${POSTGRES_PORT}|${POSTGRES_PORT:-5432}|g" \
  -e "s|\${POSTGRES_USER}|${POSTGRES_USER:-hyperllm}|g" \
  -e "s|\${POSTGRES_PASSWORD}|${POSTGRES_PASSWORD:-hyperllm}|g" \
  -e "s|\${POSTGRES_DB}|${POSTGRES_DB:-hyperllm}|g" \
  "$CONFIG" >"$tmp"

curl -fsS -X PUT \
  -H 'Content-Type: application/json' \
  --data-binary "@$tmp" \
  "$CONNECT_URL/connectors/$CONNECTOR_NAME/config" >/dev/null

echo "registered $CONNECTOR_NAME"
