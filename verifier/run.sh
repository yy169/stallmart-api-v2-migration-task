#!/usr/bin/env bash
# Usage: verifier/run.sh <workspace-dir>
# Passes (exit 0) only when the workspace builds, passes go vet and its own unit
# tests, and every black-box verifier test passes.
set -euo pipefail
here="$(cd "$(dirname "$0")" && pwd)"
ws="$(cd "${1:?usage: verifier/run.sh <workspace-dir>}" && pwd)"
race=""
if [ "$(go env CGO_ENABLED)" = "1" ] && command -v gcc >/dev/null 2>&1; then race="-race"; fi
echo "== go version: $(go version)"
echo "== workspace: $1"
echo "== step 1/2: workspace vet + unit tests ${race}"
(cd "$ws" && go vet ./... && go test $race -count=1 ./...)
echo "== step 2/2: black-box verifier ${race}"
cd "$here" && WORKSPACE="$ws" go test $race -count=1 -timeout 600s -v ./...
