#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"

"$SCRIPT_DIR/build-linux.sh" >/dev/null
# shellcheck disable=SC2086
exec "$ROOT_DIR/bin/denali-client" ${ARGS:-} "$@"
