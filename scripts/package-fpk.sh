#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
TARGET="${1:-x86}"
APP_NAME="fncleaner"
VERSION="$(awk -F= '$1=="version"{print $2}' "$ROOT_DIR/manifest")"
FNPACK_BIN="${FNPACK:-fnpack}"
DIST_DIR="$ROOT_DIR/dist"

if [ "$FNPACK_BIN" = "fnpack" ] && [ -x "$ROOT_DIR/.tools/fnpack" ]; then
  FNPACK_BIN="$ROOT_DIR/.tools/fnpack"
fi

if [[ "$FNPACK_BIN" == */* && "$FNPACK_BIN" != /* ]]; then
  FNPACK_BIN="$ROOT_DIR/$FNPACK_BIN"
fi

build_one() {
  local platform="$1"
  local arch="$2"
  local goarch="$3"
  local stage
  stage="$(mktemp -d)"

  rsync -a \
    --exclude '.git' \
    --exclude '.tools' \
    --exclude 'data' \
    --exclude 'dist' \
    --exclude 'build' \
    --exclude '*.fpk' \
    --exclude '.DS_Store' \
    "$ROOT_DIR/" "$stage/"

  rm -rf "$stage/app"
  mkdir -p "$stage/app"
  cp -a "$stage/ui" "$stage/app/ui"

  (cd "$ROOT_DIR" && CGO_ENABLED=0 GOOS=linux GOARCH="$goarch" go build -ldflags="-s -w" -o "$stage/app/$APP_NAME" ./src/)

  awk -F= -v p="$platform" -v a="$arch" '
    BEGIN { OFS="=" }
    $1=="platform" { print "platform", p; next }
    $1=="arch" { print "arch", a; next }
    { print }
  ' "$stage/manifest" > "$stage/manifest.tmp"
  mv "$stage/manifest.tmp" "$stage/manifest"

  (cd "$stage" && "$FNPACK_BIN" build --directory .)

  mkdir -p "$DIST_DIR"
  cp "$stage/$APP_NAME.fpk" "$DIST_DIR/App.Native.${APP_NAME}_${VERSION}_${platform}.fpk"
  rm -rf "$stage"
}

case "$TARGET" in
  x86)
    build_one x86 x86_64 amd64
    ;;
  arm)
    build_one arm aarch64 arm64
    ;;
  all)
    build_one x86 x86_64 amd64
    build_one arm aarch64 arm64
    ;;
  *)
    echo "Usage: $0 {x86|arm|all}" >&2
    exit 1
    ;;
esac
