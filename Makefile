# goskia Makefile. libskia.a is fetched (never committed); run `make deps` once
# before `make test`/`make build` on a fresh clone.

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

## clean: remove the fetched libskia.a
clean:
	rm -f deps/linux_amd64/libskia.a
