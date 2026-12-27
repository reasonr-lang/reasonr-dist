GO ?= go
# The standard reasonrd: the manifest (components.yaml) and the binary
# generated from it (cmd/reasonrd/main.go), the end-to-end tests (e2e/) and
# the tests that need several modules (integration/). The tests read the
# example models from the compiler module; the taxi example requires the
# auth module by version: make modules puts it into the module cache. They
# read the models outside this module: -count=1. The tests on PostgreSQL,
# MongoDB, Kafka and Vault run when REASONR_TEST_POSTGRES,
# REASONR_TEST_MONGODB, REASONR_TEST_KAFKA and REASONR_TEST_VAULT are set
# (make pg-up mongo-up kafka-up vault-up; the addresses are in the README);
# the browser tests need Chromium (reasonrd web install) and make ui.
COMPILER = $$($(GO) list -m -f '{{.Dir}}' github.com/reasonr-lang/reasonr-compiler)
UI = integration/web/testdata/ui
# The official build (plan 0024): the archive name, the platform of the Go
# command, the image.
VERSION ?= dev
OS = $$($(GO) env GOOS)
ARCH = $$($(GO) env GOARCH)
IMAGE ?= ghcr.io/reasonr-lang/reasonrd

.PHONY: all check modules main main-check install-check ui fmt-check vet lint test test-flags test-race install release offline offline-check smoke image pg-up pg-down mongo-up mongo-down kafka-up kafka-down vault-up vault-down

all: check

check: fmt-check vet lint main-check install-check test

modules:
	$(GO) build -o bin/reasonr github.com/reasonr-lang/reasonr-compiler/cmd/reasonr
	cd "$(COMPILER)/examples/taxi" && $(CURDIR)/bin/reasonr mod download

# cmd/reasonrd/main.go matches the manifest; main regenerates it.
main-check:
	$(GO) run github.com/reasonr-lang/reasonr-engine/cmd/reasonr-build -f components.yaml --main cmd/reasonrd/main.go --check

main:
	$(GO) run github.com/reasonr-lang/reasonr-engine/cmd/reasonr-build -f components.yaml --main cmd/reasonrd/main.go

# go install github.com/reasonr-lang/reasonr-dist/cmd/reasonrd@vX.Y.Z refuses a
# module whose go.mod replaces or excludes modules: versions are pinned by
# requirements.
install-check:
	@if grep -qE '^[[:space:]]*(replace|exclude)\b' go.mod; then echo "go.mod: replace and exclude break go install of reasonrd"; exit 1; fi

# The packages of the platform UI build of TestPlatformUI (from npm), of
# the compiler's version: its types name what that runtime exports, and the
# lock keeps the last release's (a release serves its own packages).
FRAMEWORK = $$($(GO) list -m -f '{{.Version}}' github.com/reasonr-lang/reasonr-compiler | sed 's/^v//')
ui:
	cd $(UI) && npm ci --no-audit --no-fund && \
	  npm install --no-save --no-audit --no-fund @reasonr/runtime@$(FRAMEWORK) @reasonr/std-ui@$(FRAMEWORK) @reasonr/vite@$(FRAMEWORK)

fmt-check:
	@out=$$(gofmt -l . | grep -v node_modules); if [ -n "$$out" ]; then echo "gofmt needed:"; echo "$$out"; exit 1; fi

vet:
	$(GO) vet ./...

lint:
	staticcheck ./...

test: modules
	$(GO) test -count=1 ./...

# The end-to-end tests once more for each framework flag set the other way
# (compiler plan 0056, F1): REASONR_FLAGS=name or -name.
test-flags: modules
	@for f in $$($(GO) run ./cmd/reasonrd flags --flipped); do \
		echo "REASONR_FLAGS=$$f"; REASONR_FLAGS=$$f $(GO) test -count=1 ./e2e/ || exit 1; \
	done

test-race: modules
	$(GO) test -race -count=1 ./...

install:
	$(GO) install ./cmd/reasonrd

# The official build of reasonrd for the platform of the Go command: the Go
# of go.mod, -trimpath and cgo — a binary plugin built for it with
# reasonr-build --host loads (plan 0024) — and its archive with the license.
# BIN: the directory of the build (bin).
BIN ?= bin
release:
	mkdir -p $(BIN)
	CGO_ENABLED=1 $(GO) build -trimpath -o $(BIN)/reasonrd ./cmd/reasonrd
	tar -czf $(BIN)/reasonrd_$(VERSION)_$(OS)_$(ARCH).tar.gz -C $(BIN) reasonrd -C $(CURDIR) LICENSE README.md

# The offline bundle of this version for the platform of the Go command
# (compiler plan 0068): the tools, the model modules of PROJECTS, the web
# driver's browsers, the npm cache of NPM's UI builds, IMAGES, the docs —
# scripts/offline.sh; offline-check runs a model with the network denied.
offline:
	scripts/offline.sh -o $(BIN) --version $(VERSION) --browsers $(foreach p,$(PROJECTS),--project $(p)) $(foreach n,$(NPM),--npm $(n)) $(if $(IMAGES),--images $(IMAGES))

offline-check:
	scripts/offline-check.sh $(BIN)/reasonr-offline-$(VERSION)-$(OS)-$(ARCH) $(MODEL) $(CUSTOMER)

# The release check: the plugin of smoke/ built for $(BIN)/reasonrd loads into it.
smoke:
	$(GO) run github.com/reasonr-lang/reasonr-engine/cmd/reasonr-build -f smoke/plugin.yaml --host $(BIN)/reasonrd -o $(BIN)/smoke.so
	$(BIN)/reasonrd plugin-smoke --plugin $(BIN)/smoke.so

# The image of the linux build bin/reasonrd (make release on linux).
image:
	rm -rf bin/image && mkdir -p bin/image/linux-$(ARCH) && cp bin/reasonrd bin/image/linux-$(ARCH)/
	docker build -t $(IMAGE):$(VERSION) -f Dockerfile bin/image

pg-up:
	docker run -d --name reasonr-pg -e POSTGRES_USER=reasonr -e POSTGRES_PASSWORD=reasonr -e POSTGRES_DB=reasonr -p 55432:5432 postgres:19

pg-down:
	docker rm -f reasonr-pg

mongo-up:
	docker run -d --name reasonr-mongo -p 27018:27017 mongo:9.0 --replSet rs0 --bind_ip_all
	until docker exec reasonr-mongo mongosh --quiet --eval 'db.runCommand({ping:1}).ok' >/dev/null 2>&1; do sleep 1; done
	docker exec reasonr-mongo mongosh --quiet --eval 'rs.initiate({_id:"rs0",members:[{_id:0,host:"localhost:27017"}]})'

mongo-down:
	docker rm -f reasonr-mongo

kafka-up:
	docker run -d --name reasonr-kafka -p 19092:9092 \
		-e KAFKA_NODE_ID=1 -e KAFKA_PROCESS_ROLES=broker,controller \
		-e KAFKA_LISTENERS=PLAINTEXT://:9092,CONTROLLER://:9093,INTERNAL://:29092 \
		-e KAFKA_ADVERTISED_LISTENERS=PLAINTEXT://localhost:19092,INTERNAL://localhost:29092 \
		-e KAFKA_CONTROLLER_LISTENER_NAMES=CONTROLLER -e KAFKA_INTER_BROKER_LISTENER_NAME=INTERNAL \
		-e KAFKA_LISTENER_SECURITY_PROTOCOL_MAP=CONTROLLER:PLAINTEXT,PLAINTEXT:PLAINTEXT,INTERNAL:PLAINTEXT \
		-e KAFKA_CONTROLLER_QUORUM_VOTERS=1@localhost:9093 \
		-e KAFKA_OFFSETS_TOPIC_REPLICATION_FACTOR=1 -e KAFKA_TRANSACTION_STATE_LOG_REPLICATION_FACTOR=1 \
		-e KAFKA_TRANSACTION_STATE_LOG_MIN_ISR=1 -e KAFKA_AUTO_CREATE_TOPICS_ENABLE=false \
		apache/kafka:4.4.0
	# The readiness probe runs inside the container: the host listener
	# advertises localhost:19092, which exists only outside, so it uses INTERNAL.
	until docker exec reasonr-kafka /opt/kafka/bin/kafka-topics.sh --bootstrap-server localhost:29092 --list >/dev/null 2>&1; do sleep 1; done

kafka-down:
	docker rm -f reasonr-kafka

vault-up:
	docker run -d --name reasonr-vault -p 18200:8200 -e VAULT_DEV_ROOT_TOKEN_ID=root -e SKIP_SETCAP=true hashicorp/vault:2.2 server -dev
	until curl -sf http://localhost:18200/v1/sys/health >/dev/null; do sleep 1; done

vault-down:
	docker rm -f reasonr-vault

# The stages of continuous delivery (reasonr-release): commit — the fast
# checks, no service and no browser (go test -short), run before every
# commit by .githooks/pre-commit (git config core.hooksPath .githooks)
# and first in a release, every repository at once; acceptance — the
# end-to-end tests against the services (REASONR_TEST_*) and through the
# UI in Chromium (reasonrd web install), after it.
.PHONY: commit acceptance artifacts
commit: fmt-check vet lint main-check install-check modules
	$(GO) test -short -count=1 ./...
acceptance: modules ui
	$(GO) test -count=1 ./e2e/ ./integration/...

# The candidate's artifacts, into REASONR_ARTIFACTS (the release's commit
# stage builds them once; the release publishes them): the official
# reasonrd for darwin/arm64 here and for linux/arm64 and linux/amd64 in
# $(GO_IMAGE) (Debian 12, glibc 2.36; amd64 emulated), each with the
# binary plugin of smoke/ built for it loaded. The container takes the
# modules from the module cache, offline, and keeps its build cache in
# ~/.reasonr-cd.
GO_IMAGE ?= golang:1.27.4-bookworm
# A worktree's .git names the checkout's: the container sees it at the same
# path, so the build stamps the same commit as on the host. The linux build
# caches outlive a candidate, and Go indexes a module's files there by its
# version alone: without the index, a later candidate of the same version
# builds its own files.
GIT_COMMON = $(abspath $(shell git rev-parse --git-common-dir))
artifacts:
	@test -n "$(REASONR_ARTIFACTS)" && test -n "$(VERSION)" || { echo "REASONR_ARTIFACTS and VERSION"; exit 1; }
	$(GO) mod download
	$(MAKE) release smoke BIN=bin/darwin-arm64 VERSION=$(VERSION)
	cp bin/darwin-arm64/reasonrd_$(VERSION)_darwin_arm64.tar.gz "$(REASONR_ARTIFACTS)/"
	for a in arm64 amd64; do \
	  mkdir -p $(HOME)/.reasonr-cd/gocache-linux-$$a && \
	  docker run --rm --label dev.reasonr.cd=1 --platform linux/$$a -v "$(CURDIR)":/src -v "$(GIT_COMMON)":"$(GIT_COMMON)":ro -v "$$($(GO) env GOMODCACHE)":/gomod \
	    -v $(HOME)/.reasonr-cd/gocache-linux-$$a:/gocache -e GOMODCACHE=/gomod -e GOCACHE=/gocache -e GOPROXY=off -e GOSUMDB=off -e GOFLAGS=-mod=mod -e GOWORK=off -e GODEBUG=goindex=0 \
	    -w /src $(GO_IMAGE) sh -c "git config --global --add safe.directory /src && make release smoke BIN=bin/linux-$$a VERSION=$(VERSION)" && \
	  cp bin/linux-$$a/reasonrd_$(VERSION)_linux_$$a.tar.gz "$(REASONR_ARTIFACTS)/" & \
	done; wait; test -f "$(REASONR_ARTIFACTS)/reasonrd_$(VERSION)_linux_arm64.tar.gz" && test -f "$(REASONR_ARTIFACTS)/reasonrd_$(VERSION)_linux_amd64.tar.gz"
