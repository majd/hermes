GOLANGCI_LINT_VERSION := 2.13.2
PLATFORMS := darwin-arm64 linux-amd64 linux-arm64 windows-amd64 windows-arm64 ios-arm64
IOS_CC = clang -arch arm64 -isysroot $$(xcrun --sdk iphoneos --show-sdk-path) -miphoneos-version-min=13.0

.PHONY: build check fmt generate lint lint-install release test test-platforms test-policy test-race

check: lint test test-platforms build

build:
	go build ./...

fmt:
	gofmt -w $$(rg --files -g '*.go')

generate:
	go generate -run profilegen ./...

lint:
	test -z "$$(gofmt -l $$(rg --files -g '*.go'))"
	golangci-lint version | grep -q "version $(GOLANGCI_LINT_VERSION) "
	golangci-lint config verify
	golangci-lint run

lint-install:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(GOLANGCI_LINT_VERSION)

release: generate
	test -n "$(VERSION)"
	mkdir -p dist/bin
	@set -e; for target in $(PLATFORMS); do ( \
		export GOOS=$${target%-*} GOARCH=$${target#*-}; \
		name=hermes-$(VERSION)-$${target/darwin/macos}; \
		bin=bin/$$name; \
		case $$target in \
			windows-*) bin=$$bin.exe ;; \
			darwin-*) export CGO_ENABLED=1 ;; \
			ios-arm64) export CGO_ENABLED=1 CC="$(IOS_CC)" ;; \
		esac; \
		echo "Building $$target"; \
		go build -ldflags="-buildid=$$name" -o "dist/$$bin" .; \
		if [ "$$target" = ios-arm64 ]; then codesign -s - "dist/$$bin"; fi; \
		tar -czf "dist/$$name.tar.gz" -C dist "$$bin"; \
	); done
	cd dist && shasum -a 256 hermes-$(VERSION)-*.tar.gz > SHA256SUMS

test:
	go test ./...

test-policy:
	go test -run TestRepositoryTestPolicy -v .

test-platforms:
	@set -e; for target in $(PLATFORMS); do ( \
		export GOOS=$${target%-*} GOARCH=$${target#*-}; \
		if [ "$$GOOS" = ios ]; then export CGO_ENABLED=1 CC="$(IOS_CC)"; fi; \
		go test -exec=true ./...; \
	); done

test-race:
	go test -race ./...
