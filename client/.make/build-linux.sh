#!/bin/bash
set -euo pipefail

BINARY_NAME="denali-client"
CMD_PATH="./client/cmd/denali"
ROOT_DIR="$(cd "$(dirname "$0")/.." && pwd)"
HOST_ARCH="$(go env GOARCH)"
GOARCH="${GOARCH:-$HOST_ARCH}"
OUT="$ROOT_DIR/bin/$BINARY_NAME"
if [ "$GOARCH" != "$HOST_ARCH" ]; then
  OUT="$ROOT_DIR/bin/$BINARY_NAME-$GOARCH"
fi

mkdir -p "$ROOT_DIR/bin"
cd "$ROOT_DIR"

export GOOS=linux
export GOARCH

go build -o "$OUT" "$CMD_PATH"
echo "Binary ready at: $OUT"
