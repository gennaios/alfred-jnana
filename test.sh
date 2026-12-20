#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

export CGO_ENABLED=1
export CGO_CFLAGS="-DSQLITE_ENABLE_STAT4 -DSQLITE_ENABLE_DBSTAT_VTAB -DSQLITE_MAX_EXPR_DEPTH=0"

go test -tags "fts5" "$@" ./...
