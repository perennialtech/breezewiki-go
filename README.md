# breezewiki-go

A Go rewrite of [BreezeWiki](https://gitdab.com/cadence/breezewiki), an
alternative frontend for Fandom wikis. It serves Fandom wiki pages and search
results, removes unwanted Fandom elements, and provides local and proxied
static resources. The web server, HTML transformation, and wiki-directory
downloader are written in Go.

This project derives from BreezeWiki's source and keeps its **AGPL-3.0** license,
static assets, and attribution to the original BreezeWiki contributors. It is
not affiliated with Fandom.

## Public instances

Community-hosted public instances of `breezewiki-go`:

| Instance | Aliases | Operator |
| --- | --- | --- |
| [breezewiki.perennialte.ch](https://breezewiki.perennialte.ch/) | [bw.perennialte.ch](https://bw.perennialte.ch/) | [@perennialtech](https://github.com/perennialtech) |

To add, update, or remove a public instance, [open an instance list request](https://github.com/perennialtech/breezewiki-go/issues/new?template=public-instance.yml) or submit a pull request updating this table.

## Open a Fandom link in BreezeWiki

Paste the entire Fandom wiki URL after your BreezeWiki instance's address and a
slash. For example,
`https://breeze.example/https://undertale.fandom.com/wiki/Hot_Dog...%3F#Trivia`
opens `/undertale/wiki/Hot_Dog...%3F#Trivia` on that instance. URLs without a
scheme and old `wikia.com` wiki links work too.

## Build and run

Go 1.26 or later is required. Run `make ci` to test, vet, and build every
package. Build the server and run it with default configuration:

```sh
go build -o breezewiki ./cmd/breezewiki
./breezewiki
```

The complete list of supported configuration keys, descriptions, and
defaults is available from the binary's `-help-config` option. The generated
[`config.example.ini`](config.example.ini) and [`.env.example`](.env.example)
include every setting with its default and description. Run
`make generate-config-examples` after changing a setting; `make ci` checks
that both files are current.

The default port is `10416`. A `config.ini` file is optional. The server embeds
its CSS, JavaScript, fonts, and artwork; it does not need the source checkout or
a `static/` directory after installation. To use a custom `static/` directory,
pass `-root /path/to/root` (where that root contains `static/`). Use
`-config /path/to/config.ini` for a different configuration file.

Copy `config.example.ini` to `config.ini` to customise file-based settings.

`BW_` environment variables override file settings. Nested settings use `::`,
for example `env 'BW_FEATURE_JSONP::ENABLED=false' ./breezewiki` to load pages
server-side rather than through browser JSONP and a same-origin POST. Other
settings include `strict_proxy` and `feature_search_suggestions`. Theme and
notice preferences are stored in browser cookies.

The Fandom HTTP transport uses browser-compatible TLS and HTTP/2 settings
because Fandom's edge currently rejects Go's default HTTP fingerprint. Access
may still depend on Fandom's availability and anti-bot policies.

## Docker

Run the published image:

```sh
docker run --rm --read-only --cap-drop=ALL \
  --security-opt=no-new-privileges --publish 10416:10416 \
  ghcr.io/perennialtech/breezewiki-go:latest
```

Open `http://localhost:10416`. Alternatively, use the included `compose.yaml`:

```sh
docker compose up -d
```

The container runs as a non-root user, listens on all interfaces at port
`10416`, and uses embedded assets. Both examples run with a read-only root
filesystem, dropped Linux capabilities, and no privilege escalation. The
container supports the same `BW_` environment variables as the native server.
Copy `.env.example` to `.env` and pass `--env-file .env` to `docker run` to
customise them. Nested names use `::`, which shells cannot source as variables.
Alternatively, pass `-e BW_ACCESS_LOG::ENABLED=true` to `docker run` to log
requests.

## Other tools and development

Run `go run ./cmd/breezewiki-wikinames` to update `wiki-names.json` from
Fandom's public wiki directory. The file is generated and ignored by Git.

Run `make ci` for `go test ./...`, `go vet ./...`, and `go build ./...`;
`go test -race ./...` also passes. Integration tests use a local mock
MediaWiki API to verify pages, search, and static resources.

Run `make test-e2e` to exercise real wiki routes end to end against a local
fixture upstream across Chromium, Firefox, and WebKit, or `make gate` to run
both `make ci` and `make test-e2e`. For fast iteration on a single engine, pass
Playwright flags via `ARGS`, for example `make test-e2e ARGS="--project=chromium -x"`.

This is a language rewrite, not a byte-identical Racket port. Go's HTML5
parser can differ on malformed markup, and Racket's development hot-reload
workflow is replaced by building and rerunning the Go binary.
