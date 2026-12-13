export CGO_ENABLED := 0
export GOARCH := amd64
BUILD = go build -trimpath -buildvcs=false -ldflags="-s -w"

.PHONY: build test
build:
	GOOS=linux $(BUILD) -o dist/cerebras-linux-amd64 .
	GOOS=windows $(BUILD) -o dist/cerebras-windows-amd64.exe .
	cd dist && sha256sum cerebras-linux-amd64 cerebras-windows-amd64.exe > SHA256SUMS

test:
	go vet ./...
	go test ./...
