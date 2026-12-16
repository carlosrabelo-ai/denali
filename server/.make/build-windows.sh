#!/bin/bash
set -euo pipefail

# Windows Server 2008 R2 is Windows 6.1. Go 1.20.14 is the last toolchain that
# still starts there. The host Go is fine for tests; this script switches
# toolchains for the binary that is copied to the print server.

CMD_PATH="./server/cmd/denali"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
GOARCH="${GOARCH:-amd64}"
OUT="$ROOT_DIR/bin/denali.exe"
if [ "$GOARCH" != "amd64" ]; then
  OUT="$ROOT_DIR/bin/denali-$GOARCH.exe"
fi

mkdir -p "$ROOT_DIR/bin"
cd "$ROOT_DIR"

export GOTOOLCHAIN=go1.20.14
export GOOS=windows
export GOARCH
export CGO_ENABLED=0

go build -o "$OUT" "$CMD_PATH"
echo "Binary ready at: $OUT"
