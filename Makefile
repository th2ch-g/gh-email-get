BINARY := gh-email-get
PKG    := ./...

.PHONY: all build test vet fmt fmt-check tidy install uninstall clean help

all: build

build:
	go build -o $(BINARY) .

test:
	go test $(PKG)

vet:
	go vet $(PKG)

fmt:
	gofmt -w .

fmt-check:
	@diff=$$(gofmt -l .); \
	if [ -n "$$diff" ]; then \
		echo "gofmt needed:"; echo "$$diff"; exit 1; \
	fi

tidy:
	go mod tidy

# Install as a gh extension from this checkout (overwrites any existing install).
install: build
	gh extension remove email-get >/dev/null 2>&1 || true
	gh extension install .

uninstall:
	gh extension remove email-get

clean:
	rm -f $(BINARY)
	rm -rf dist/

help:
	@echo "Targets:"
	@echo "  build       build the $(BINARY) binary"
	@echo "  test        run go tests"
	@echo "  vet         run go vet"
	@echo "  fmt         apply gofmt"
	@echo "  fmt-check   fail if any file needs gofmt"
	@echo "  tidy        run go mod tidy"
	@echo "  install     (re)install as a gh extension from this checkout"
	@echo "  uninstall   remove the gh extension"
	@echo "  clean       remove built artifacts"
