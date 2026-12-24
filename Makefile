GOLANGCI_LINT_VERSION := 2.13.2
PLATFORM_TEST := go test -exec=true ./...

.PHONY: build check fmt lint lint-install test test-platforms test-policy test-race

check: lint test test-platforms build

build:
	go build ./...

fmt:
	gofmt -w $$(rg --files -g '*.go')

lint:
	test -z "$$(gofmt -l $$(rg --files -g '*.go'))"
	golangci-lint version | grep -q "version $(GOLANGCI_LINT_VERSION) "
	golangci-lint config verify
	golangci-lint run

lint-install:
	go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v$(GOLANGCI_LINT_VERSION)

test:
	go test ./...

test-policy:
	go test -run TestRepositoryTestPolicy -v .

test-platforms:
	GOOS=darwin GOARCH=amd64 $(PLATFORM_TEST)
	GOOS=darwin GOARCH=arm64 $(PLATFORM_TEST)
	GOOS=linux GOARCH=amd64 $(PLATFORM_TEST)
	GOOS=linux GOARCH=arm64 $(PLATFORM_TEST)
	GOOS=windows GOARCH=amd64 $(PLATFORM_TEST)
	GOOS=windows GOARCH=arm64 $(PLATFORM_TEST)
	GOOS=windows GOARCH=386 $(PLATFORM_TEST)
	CGO_ENABLED=1 GOOS=ios GOARCH=amd64 CC="$$(go env GOROOT)/misc/ios/clangwrap.sh" $(PLATFORM_TEST)
	CGO_ENABLED=1 GOOS=ios GOARCH=arm64 CC="$$(go env GOROOT)/misc/ios/clangwrap.sh" $(PLATFORM_TEST)

test-race:
	go test -race ./...
