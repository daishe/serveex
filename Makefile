
BIN_DIR = $(shell pwd)/bin
GIT_TAG ?= "0.0.0-dev"
GIT_COMMIT ?= "?"

GO_SOURCE := $(shell find . -path ./tools -prune -o -type f -name '*.go' -print)

define goBuild
GOOS=$(1) GOARCH=$(2) go build -ldflags="-X 'main.Version=$(GIT_TAG)' -X 'main.Commit=$(GIT_COMMIT)'" -o $(3) -v ./cmd/serveex
endef

.PHONY: all
all: lint test dist

.PHONY: clean
clean: dist-clean tools-clean
	rm -rf dependencies

.PHONY: tidy
tidy:
	go mod tidy
	cd tools && go mod tidy

.PHONY: update
update:
	go get -t -u all
	go mod tidy
	cd tools && go list -f '{{if and (not .Indirect) (not .Main)}}{{.Path}}{{end}}' -m all | xargs go get --tags tools -t -u
	cd tools && go mod tidy

dependencies: go.mod go.sum
	go mod download
	touch dependencies

.PHONY: lint
lint: bin/golangci-lint
	bin/golangci-lint config verify
	bin/golangci-lint run

.PHONY: test
test: dependencies
	go test -count 1 -timeout 5m ./...

.PHONY: build
build: dist/serveex

.PHONY: dist
dist: build dist/serveex-linux-amd64 dist/serveex-linux-arm64 dist/serveex-windows-amd64.exe dist/serveex-windows-arm64.exe dist/serveex-darwin-amd64 dist/serveex-darwin-arm64

.PHONY: dist-clean
dist-clean:
	rm -rf dist

dist/serveex: $(GO_SOURCE) dependencies
	$(call goBuild,,,dist/serveex)

dist/serveex-linux-amd64: $(GO_SOURCE) dependencies
	$(call goBuild,linux,amd64,dist/serveex-linux-amd64)

dist/serveex-linux-arm64: $(GO_SOURCE) dependencies
	$(call goBuild,linux,arm64,dist/serveex-linux-arm64)

dist/serveex-windows-amd64.exe: $(GO_SOURCE) dependencies
	$(call goBuild,windows,amd64,dist/serveex-windows-amd64.exe)

dist/serveex-windows-arm64.exe: $(GO_SOURCE) dependencies
	$(call goBuild,windows,arm64,dist/serveex-windows-arm64.exe)

dist/serveex-darwin-amd64: $(GO_SOURCE) dependencies
	$(call goBuild,darwin,amd64,dist/serveex-darwin-amd64)

dist/serveex-darwin-arm64: $(GO_SOURCE) dependencies
	$(call goBuild,darwin,arm64,dist/serveex-darwin-arm64)

.PHONY: dist/serveex-windows-amd64
dist/serveex-windows-amd64: dist/serveex-windows-amd64.exe

.PHONY: dist/serveex-windows-arm64
dist/serveex-windows-arm64: dist/serveex-windows-arm64.exe


.PHONY: tools
tools: bin/buf bin/golangci-lint bin/protoc-gen-buf-breaking bin/protoc-gen-buf-lint bin/protoc-gen-go

.PHONY: tools-clean
tools-clean:
	rm -rf bin
	rm -rf tools/dependencies

tools/dependencies: tools/go.mod tools/go.sum tools/tools.go
	cd tools && go mod download
	touch tools/dependencies

bin/buf: tools/dependencies
	cd tools && go build -o ../bin/buf github.com/bufbuild/buf/cmd/buf

bin/golangci-lint: tools/dependencies
	cd tools && go build -o ../bin/golangci-lint github.com/golangci/golangci-lint/v2/cmd/golangci-lint

bin/protoc-gen-buf-breaking: tools/dependencies
	cd tools && go build -o ../bin/protoc-gen-buf-breaking github.com/bufbuild/buf/cmd/protoc-gen-buf-breaking

bin/protoc-gen-buf-lint: tools/dependencies
	cd tools && go build -o ../bin/protoc-gen-buf-lint github.com/bufbuild/buf/cmd/protoc-gen-buf-lint

bin/protoc-gen-go: tools/dependencies
	cd tools && go build -o ../bin/protoc-gen-go google.golang.org/protobuf/cmd/protoc-gen-go

.PHONY: proto
proto: bin/buf bin/protoc-gen-buf-breaking bin/protoc-gen-buf-lint bin/protoc-gen-go
	PATH="$(BIN_DIR):$$PATH" buf lint
	rm -rf api
	PATH="$(BIN_DIR):$$PATH" buf generate
