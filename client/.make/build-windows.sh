#!/bin/bash
set -euo pipefail

# The client runs on the teacher PC. Go 1.20.14 still starts on Windows 7,
# which is the desktop that matches Windows Server 2008 R2.

CMD_PATH="./client/cmd/denali"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
GOARCH="${GOARCH:-amd64}"
OUT="$ROOT_DIR/bin/denali-client.exe"
if [ "$GOARCH" != "amd64" ]; then
  OUT="$ROOT_DIR/bin/denali-client-$GOARCH.exe"
fi

mkdir -p "$ROOT_DIR/bin"
cd "$ROOT_DIR"

export GOTOOLCHAIN=go1.20.14
export GOOS=windows
export GOARCH
export CGO_ENABLED=0

go build -o "$OUT" "$CMD_PATH"
echo "Binary ready at: $OUT"
