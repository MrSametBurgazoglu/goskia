# goskia Makefile. libskia.a is COMMITTED to the repo (14 MB, far under
# GitHub's 100 MB per-file limit), so a fresh clone — and, critically, the Go
# module cache, which is read-only and can never be written to after download —
# builds with zero setup. `make deps` re-downloads and re-verifies it, which is
# how the pin is upgraded, not how a build is bootstrapped.

GOFLAGS ?=
CC_CXX  := CC=clang CXX=clang++

.PHONY: deps test build vet fmt clean

## deps: download + sha256-verify the pinned libskia.a into deps/linux_amd64/
deps:
	go run scripts/fetch-libskia.go

## test: run the Go test suite (requires `make deps` first)
test:
	$(CC_CXX) go test -count=1 $(GOFLAGS) .

## build: compile the package (requires `make deps` first)
build:
	$(CC_CXX) go build ./...

## vet: go vet
vet:
	$(CC_CXX) go vet .

## fmt: gofmt the Go sources
fmt:
	gofmt -w .

## clean: remove build artifacts (libskia.a is committed and stays)
clean:
	go clean
