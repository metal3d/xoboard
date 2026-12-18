GO ?= go
TAGS ?= wayland
BIN ?= xoboard
DIST ?= dist
ARCH ?= amd64

.PHONY: build run test vet fmt clean package-linux package-windows release changelog

build:
	$(GO) build -tags "$(TAGS)" -o $(BIN) .

run: build
	./$(BIN)

test:
	$(GO) test -tags "$(TAGS)" ./...

vet:
	$(GO) vet -tags "$(TAGS)" ./...

fmt:
	gofmt -w $$(find . -name '*.go' -not -path './vendor/*')

package-linux:
	$(GO) run ./tools/package -target linux -arch "$(ARCH)" -dist "$(DIST)" -go "$(GO)" -tags "$(TAGS)"

package-windows:
	$(GO) run ./tools/package -target windows -arch "$(ARCH)" -dist "$(DIST)" -go "$(GO)" -tags "$(TAGS)"

release:
	rm -f $(DIST)/XOboard-* $(DIST)/SHA256SUMS
	$(GO) run ./tools/package -target all -arch "$(ARCH)" -dist "$(DIST)" -go "$(GO)" -tags "$(TAGS)"

changelog:
	git cliff --config cliff.toml --output CHANGELOG.md

clean:
	rm -f $(BIN)
	rm -rf $(DIST)
