#!/bin/sh
# Builds the real loadtest engine (../cmd/loadtest) for the browser, next to
# Go's own loader. Both land in public/, so they are served as they are.
set -e
cd "$(dirname "$0")/.."
GOOS=js GOARCH=wasm go build -trimpath -ldflags="-s -w" -o public/loadtest.wasm ../cmd/loadtest
cp "$(go env GOROOT)/lib/wasm/wasm_exec.js" public/wasm_exec.js
