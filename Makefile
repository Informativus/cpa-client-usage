GOOS := $(shell go env GOOS)
GOARCH := $(shell go env GOARCH)
EXT := so
ifeq ($(GOOS),darwin)
EXT := dylib
endif
ifeq ($(GOOS),windows)
EXT := dll
endif
LIB := dist/client-usage.$(EXT)

.PHONY: ui build test verify package
ui:
	cd web && npm ci --no-audit --no-fund && npm run build
build:
	mkdir -p dist
	go build -buildmode=c-shared -trimpath -ldflags='-s -w' -o $(LIB) ./cmd/plugin
test:
	go test -race ./...
	go vet ./...
	cd web && npm test
verify: ui test build
	python3 scripts/native-smoke.py $(LIB)
package: ui build
	python3 scripts/package.py $(LIB) $(GOOS) $(GOARCH)
