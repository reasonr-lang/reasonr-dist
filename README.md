# ReasonR distribution

[![CI](https://github.com/reasonr-lang/reasonr-dist/actions/workflows/ci.yml/badge.svg)](https://github.com/reasonr-lang/reasonr-dist/actions/workflows/ci.yml) [![coverage](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Freasonr-lang%2Freasonr-site%2Fstatus%2Freasonr-dist%2Fcoverage.json)](https://reasonr.dev/status/) [![tests](https://img.shields.io/endpoint?url=https%3A%2F%2Fraw.githubusercontent.com%2Freasonr-lang%2Freasonr-site%2Fstatus%2Freasonr-dist%2Ftests.json)](https://reasonr.dev/status/) [![release](https://img.shields.io/github/v/tag/reasonr-lang/reasonr-dist?filter=v*&label=release)](https://github.com/reasonr-lang/reasonr-dist/tags) [![license](https://img.shields.io/badge/license-Apache--2.0-blue)](LICENSE) [![Go reference](https://pkg.go.dev/badge/github.com/reasonr-lang/reasonr-dist.svg)](https://pkg.go.dev/github.com/reasonr-lang/reasonr-dist)

The standard `reasonrd`: the [engine](https://github.com/reasonr-lang/reasonr-engine) with the official plugins — the engine kind [stateless](https://github.com/reasonr-lang/reasonr-stateless), the [PostgreSQL](https://github.com/reasonr-lang/reasonr-postgres), [ClickHouse](https://github.com/reasonr-lang/reasonr-clickhouse) (the analytics), [MongoDB](https://github.com/reasonr-lang/reasonr-mongodb) and [Kafka](https://github.com/reasonr-lang/reasonr-kafka) adapters, the [Vault](https://github.com/reasonr-lang/reasonr-vault) KMS, the [web](https://github.com/reasonr-lang/reasonr-web) bundle and test driver. Nothing requires this module: it requires everything (plan 0022, decision 6).

The official builds (plan 0024) are on the [releases](https://github.com/reasonr-lang/reasonr-dist/releases) — linux/amd64, linux/arm64 (glibc 2.36+) and darwin/arm64, with `SHA256SUMS` signed by cosign keyless — and in the image `ghcr.io/reasonr-lang/reasonrd`. They are built with cgo and `-trimpath` and load binary plugins (`plugins:` in `engine.yaml`, the [engine README](https://github.com/reasonr-lang/reasonr-engine#binary-plugins)):

```bash
v=0.8.2; a=reasonrd_${v}_$(go env GOOS)_$(go env GOARCH).tar.gz
curl -fsSLO https://github.com/reasonr-lang/reasonr-dist/releases/download/v$v/$a
for f in SHA256SUMS SHA256SUMS.sigstore.json; do curl -fsSLO https://github.com/reasonr-lang/reasonr-dist/releases/download/v$v/$f; done
id=https://github.com/reasonr-lang/reasonr-dist/.github/workflows/release.yml@refs/tags/v$v
cosign verify-blob --bundle SHA256SUMS.sigstore.json --certificate-identity $id \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com SHA256SUMS   # from 0.7.7
grep " $a$" SHA256SUMS | shasum -a 256 -c -
tar -xzf $a reasonrd
docker pull ghcr.io/reasonr-lang/reasonrd:$v
cosign verify --certificate-identity $id --certificate-oidc-issuer https://token.actions.githubusercontent.com ghcr.io/reasonr-lang/reasonrd:$v
go install github.com/reasonr-lang/reasonr-dist/cmd/reasonrd@latest   # from source: a plugin for it is built with reasonr-build --host
```

**Offline.** `make offline VERSION=… PROJECTS=… NPM=… IMAGES=…` (`scripts/offline.sh`) builds, online, one archive for a contour with no network: `reasonr` and `reasonrd`, the model modules the projects require, the web driver's Node driver and browsers, the npm cache of the UI builds, the images (`docker save`), the documentation, `env.sh` that points every tool at the bundle and keeps them offline (`GOPROXY=off`, npm offline), a `MANIFEST` of checksums. ReasonR has no license server and calls nowhere: its license is in the bundle. `make offline-check MODEL=… CUSTOMER=…` checks and tests a model and a customer's project against its package with the network denied (macOS `sandbox-exec`).

| What | Where |
|---|---|
| The manifest of the official set: the engine, the contract of plugins and the plugins with their versions | `components.yaml` |
| The binary, generated from the manifest (`reasonr-build --main`; `make main`, compared by `make main-check`) | `cmd/reasonrd/main.go` |
| Configuration examples: in memory, PostgreSQL | `engine.example.yaml`, `engine.postgres.yaml` |
| The end-to-end tests of the server: the adapters, the bus, the integration service, personal data, the split by bounded contexts | `e2e/` |
| The tests that need several modules: the adapters on the example models through the engine, the web driver in a browser, a platform's own UI build | `integration/postgres`, `integration/mongodb`, `integration/web` (`testdata/ui`) |

```bash
make check                              # gofmt, vet, staticcheck, main.go against the manifest, the tests
make pg-up mongo-up kafka-up vault-up   # the databases, the bus and the KMS of the tests in Docker
REASONR_TEST_POSTGRES=postgres://reasonr:reasonr@localhost:55432/reasonr \
REASONR_TEST_MONGODB='mongodb://localhost:27018/?directConnection=true' \
REASONR_TEST_KAFKA=localhost:19092 REASONR_TEST_VAULT=http://localhost:18200 make test   # the tests on them run too
reasonrd web install && make ui         # Chromium and the packages of the platform UI build: the browser tests run too
make main                               # regenerate cmd/reasonrd/main.go after a change of components.yaml
make release smoke                      # the official build for this platform, and a binary plugin built for it loads
make image                              # the image of a linux build (on linux)
```

A new version of a plugin is a version in `components.yaml` and `go.mod`; the tests of the distribution run every plugin on the example models.

A release is a tag `vX.Y.Z`: its workflow publishes the official builds to the GitHub release and the image `ghcr.io/reasonr-lang/reasonrd:X.Y.Z` (and `:latest`), both signed by cosign keyless with the workflow's identity on the tag (no key to keep; the signatures are in the public transparency log).
