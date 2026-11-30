# Development and verification workflow

## Gating changes

Gate all code, template, static asset, and route changes on:

```sh
make gate
```

`make gate` runs `make ci` (`go test ./...`, `go vet ./...`, `go build ./...`, and config example checks) followed by `make test-e2e` (Playwright tests across Chromium, Firefox, and WebKit against the real `breezewiki-go` HTTP server).

## Fast iteration loop

- Run a single engine while iterating on templates, JS, CSS, or routes (~1.5s):
  ```sh
  make test-e2e ARGS="--project=chromium -x"
  ```
- Filter to a specific spec or test name:
  ```sh
  make test-e2e ARGS="--project=chromium -g map"
  ```
- Run the full cross-browser suite across Chromium, Firefox, and WebKit (~4s):
  ```sh
  make test-e2e
  ```

`e2e/run.sh` caches the compiled `e2e/.bin/e2e-server` binary (skipping Go rebuilds when only `static/` or test files change), loads `static/` from disk via `-root ..`, picks a free loopback port automatically, and invokes `./node_modules/.bin/playwright` directly. On Arch Linux, full multi-engine runs automatically execute inside `mcr.microsoft.com/playwright:v1.65.1-noble` for WebKit compatibility while single-project Chromium/Firefox runs execute natively.
