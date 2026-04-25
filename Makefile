BIN_DIR := bin
LDFLAGS := -s -w

.PHONY: test build release linux-amd64 linux-amd64-static linux-arm64 windows-amd64

test:
	go test ./...

build:
	go build ./...

release: linux-amd64 linux-arm64 windows-amd64

linux-amd64:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -buildmode=pie -trimpath -ldflags='$(LDFLAGS)' -o $(BIN_DIR)/clash-speedtest-linux-amd64 .

linux-amd64-static:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 go build -trimpath -ldflags='$(LDFLAGS)' -o $(BIN_DIR)/clash-speedtest-linux-amd64-static .

linux-arm64:
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -ldflags='$(LDFLAGS)' -o $(BIN_DIR)/clash-speedtest-linux-arm64 .

windows-amd64:
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 GOAMD64=v1 go build -trimpath -ldflags='$(LDFLAGS)' -o $(BIN_DIR)/clash-speedtest-windows-amd64.exe .
