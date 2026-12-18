.PHONY: run test vet build web check docker

GO ?= go
BINARY := bin/nook
LDFLAGS := -s -w

run:
	NOOK_DATA_DIR=$${NOOK_DATA_DIR:-./data} $(GO) run ./cmd/nook

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

web:
	npm --prefix web ci
	npm --prefix web run build

build:
	CGO_ENABLED=0 $(GO) build -trimpath -ldflags='$(LDFLAGS)' -o $(BINARY) ./cmd/nook

check: vet test build

# BuildKit (Docker Buildx) is required. GitHub Actions sets it up.
docker:
	docker build --target prod -t nook:dev .
