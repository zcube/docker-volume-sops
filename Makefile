PLUGIN_NAME ?= ghcr.io/zcube/docker-volume-sops
TAG         ?= latest
ARCH        ?= $(shell go env GOARCH)
VERSION     ?= dev
BIN         ?= docker-secrets

.PHONY: build vet test clean rootfs plugin plugin-enable plugin-disable plugin-rm plugin-push demo

## build the plugin binary for the host
build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.version=$(VERSION)" -o $(BIN) .

vet:
	go vet ./...

test:
	go test ./...

clean:
	rm -rf $(BIN) plugin

## assemble the plugin rootfs (cross-compiles the binary; no Docker build needed)
rootfs:
	VERSION=$(VERSION) TAG=$(TAG) ./hack/build-rootfs.sh $(ARCH) plugin

## create the managed plugin locally from ./plugin
plugin: rootfs
	-docker plugin rm -f $(PLUGIN_NAME):$(TAG) 2>/dev/null || true
	docker plugin create $(PLUGIN_NAME):$(TAG) ./plugin

plugin-enable:
	docker plugin enable $(PLUGIN_NAME):$(TAG)

plugin-disable:
	docker plugin disable -f $(PLUGIN_NAME):$(TAG)

plugin-rm:
	docker plugin rm -f $(PLUGIN_NAME):$(TAG)

## push to the registry (run `docker login <registry>` first)
plugin-push: plugin
	docker plugin push $(PLUGIN_NAME):$(TAG)

## generate an age key + sample encrypted secret under ./examples (local testing)
demo:
	./examples/setup-demo.sh
