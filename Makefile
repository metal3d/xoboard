GO ?= go
TAGS ?= wayland
BIN ?= xoboard

.PHONY: build run test vet fmt clean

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

clean:
	rm -f $(BIN)
