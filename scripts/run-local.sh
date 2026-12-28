#!/usr/bin/env bash
# Start both services from a workspace (default: ./workspace) for manual use.
# Usage: scripts/run-local.sh [workspace-dir]            (Ctrl-C stops both)
#        STORE=file DATA_ROOT=.data scripts/run-local.sh solution
# With STORE=file, inventory-svc uses $DATA_ROOT/inventory and order-svc
# $DATA_ROOT/orders (relative to the workspace directory).
set -euo pipefail
ws="$(cd "${1:-$(dirname "$0")/../workspace}" && pwd)"
cd "$ws"
mkdir -p .bin
go build -o .bin/inventory-svc ./cmd/inventory-svc
go build -o .bin/order-svc ./cmd/order-svc
root="${DATA_ROOT:-.data}"
INVENTORY_ADDR=127.0.0.1:8081 DATA_DIR="$root/inventory" .bin/inventory-svc & inv=$!
ORDER_ADDR=127.0.0.1:8080 INVENTORY_URL=http://127.0.0.1:8081 DATA_DIR="$root/orders" .bin/order-svc & ord=$!
trap 'kill $inv $ord 2>/dev/null' EXIT INT TERM
echo "inventory-svc http://127.0.0.1:8081   order-svc http://127.0.0.1:8080   STORE=${STORE:-memory}"
wait
