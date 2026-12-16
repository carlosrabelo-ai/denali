#!/bin/bash
set -euo pipefail

SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"
ROOT_DIR="$(cd "$SCRIPT_DIR/.." && pwd)"
REPO_DIR="$(cd "$ROOT_DIR/.." && pwd)"
DEV_DATA="$REPO_DIR/dev/data"
DEV_LOGS="$REPO_DIR/dev/logs"
EXAMPLE_SETTINGS="$REPO_DIR/denali-settings.example.json"

CMD_ARGS=()
if [ -n "${ARGS:-}" ]; then
  # shellcheck disable=SC2206
  EXTRA_ARGS=(${ARGS})
  CMD_ARGS+=("${EXTRA_ARGS[@]}")
fi
if [ "$#" -gt 0 ]; then
  CMD_ARGS+=("$@")
fi

has_help=false
has_settings=false
has_log=false
for arg in ${CMD_ARGS[@]+"${CMD_ARGS[@]}"}; do
  case "$arg" in
    --help|-h|-help)
      has_help=true
      ;;
    --settings|-settings|--settings=*|-settings=*)
      has_settings=true
      ;;
    --log|-log|--log=*|-log=*)
      has_log=true
      ;;
  esac
done

RUN_ARGS=()
if [ "$has_help" = false ]; then
  if [ "$has_settings" = false ]; then
    mkdir -p "$DEV_DATA"
    chmod 700 "$DEV_DATA"
    DEV_SETTINGS="$DEV_DATA/denali-settings.json"
    if [ ! -e "$DEV_SETTINGS" ] && [ -f "$EXAMPLE_SETTINGS" ]; then
      cp "$EXAMPLE_SETTINGS" "$DEV_SETTINGS"
      chmod 600 "$DEV_SETTINGS"
    fi
    RUN_ARGS+=(--settings "$DEV_SETTINGS")
  fi
  if [ "$has_log" = false ]; then
    mkdir -p "$DEV_LOGS"
    chmod 700 "$DEV_LOGS"
    RUN_ARGS+=(--log "$DEV_LOGS/denali.log")
  fi
fi
if [ "${#CMD_ARGS[@]}" -gt 0 ]; then
  RUN_ARGS+=("${CMD_ARGS[@]}")
fi

"$SCRIPT_DIR/build-linux.sh" >/dev/null
exec "$ROOT_DIR/bin/denali" ${RUN_ARGS[@]+"${RUN_ARGS[@]}"}
