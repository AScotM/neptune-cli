GO ?= go
BINARY := neptune-cli

.PHONY: all build test vet fmt clean
all: build

build:
	$(GO) build -trimpath -o $(BINARY) .

test:
	$(GO) test ./...

vet:
	$(GO) vet ./...

fmt:
	$(GO) fmt ./...

clean:
	rm -f $(BINARY)
