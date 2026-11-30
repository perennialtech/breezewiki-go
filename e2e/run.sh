#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
E2E_DIR="$ROOT_DIR/e2e"
BIN_PATH="$E2E_DIR/.bin/e2e-server"
PW_IMAGE="${E2E_PLAYWRIGHT_IMAGE:-mcr.microsoft.com/playwright:v1.65.1-noble}"

# Rebuild the Go E2E server binary only when Go inputs are newer than the binary.
needs_build=0
if [ ! -x "$BIN_PATH" ]; then
  needs_build=1
elif [ -n "$(find "$ROOT_DIR/internal" "$ROOT_DIR/e2e/server" "$ROOT_DIR/assets.go" "$ROOT_DIR/go.mod" "$ROOT_DIR/go.sum" \
  -type f \( -name '*.go' -o -name 'go.mod' -o -name 'go.sum' \) -newer "$BIN_PATH" -print -quit 2>/dev/null)" ]; then
  needs_build=1
fi

if [ "$needs_build" -eq 1 ]; then
  mkdir -p "$(dirname "$BIN_PATH")"
  (cd "$ROOT_DIR" && CGO_ENABLED=0 go build -o "$BIN_PATH" ./e2e/server)
fi

if [ ! -x "$E2E_DIR/node_modules/.bin/playwright" ]; then
  (cd "$E2E_DIR" && npm ci --no-audit --no-fund)
fi

# Pick a free loopback port unless E2E_PORT is explicitly supplied.
if [ -z "${E2E_PORT:-}" ]; then
  E2E_PORT="$(node -e 'const net=require("net");const s=net.createServer();s.listen(0,"127.0.0.1",()=>{console.log(s.address().port);s.close();});')"
fi

# Use the official Playwright Docker image when requested or on Arch Linux
# (where native WebKit lacks Ubuntu-packaged shared libraries) unless a
# non-WebKit single-project run was requested.
use_docker="${E2E_DOCKER:-auto}"
if [ "$use_docker" = "auto" ]; then
  if [ -f /etc/arch-release ] && command -v docker >/dev/null 2>&1; then
    case " $* " in
      *"--project=chromium"*|*"--project chromium"*|*"--project=firefox"*|*"--project firefox"*)
        use_docker=0
        ;;
      *)
        use_docker=1
        ;;
    esac
  else
    use_docker=0
  fi
fi

if [ "$use_docker" = "1" ]; then
  exec docker run --rm --init --ipc=host \
    --user "$(id -u):$(id -g)" \
    -v "$ROOT_DIR:/work" \
    -w /work/e2e \
    -e HOME=/tmp \
    -e E2E_PORT="$E2E_PORT" \
    -e E2E_SERVER_BIN="/work/e2e/.bin/e2e-server" \
    -e CI="${CI:-}" \
    "$PW_IMAGE" \
    ./node_modules/.bin/playwright test "$@"
else
  cd "$E2E_DIR"
  exec env E2E_PORT="$E2E_PORT" E2E_SERVER_BIN="$BIN_PATH" \
    ./node_modules/.bin/playwright test "$@"
fi
