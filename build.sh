#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")"

go mod tidy

export CGO_ENABLED=1
export CGO_CFLAGS="-DSQLITE_ENABLE_STAT4 -DSQLITE_ENABLE_DBSTAT_VTAB -DSQLITE_MAX_EXPR_DEPTH=0"

go build -trimpath -ldflags="-s -w" -tags "fts5" -o jnana ./cmd/jnana
