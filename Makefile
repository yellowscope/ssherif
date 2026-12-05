BINARY := bin/ssherif
VERSION ?= $(shell git describe --tags --always --dirty 2>/dev/null | sed 's/^v//' | grep . || echo dev)
LDFLAGS := -X ssherif/internal/version.Version=$(VERSION)

.PHONY: build run test vet fmt tidy clean cross

build:
	go build -ldflags "$(LDFLAGS)" -o $(BINARY) .

run:
	go run -ldflags "$(LDFLAGS)" . $(ARGS)

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

tidy:
	go mod tidy

clean:
	rm -rf bin

cross:
	mkdir -p bin/linux-amd64 bin/darwin-arm64 bin/darwin-amd64 bin/windows-amd64
	GOOS=linux GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/linux-amd64/ssherif .
	GOOS=darwin GOARCH=arm64 go build -ldflags "$(LDFLAGS)" -o bin/darwin-arm64/ssherif .
	GOOS=darwin GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/darwin-amd64/ssherif .
	GOOS=windows GOARCH=amd64 go build -ldflags "$(LDFLAGS)" -o bin/windows-amd64/ssherif.exe .
