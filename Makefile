.PHONY: all test build mcp clean
all: test build mcp
test:
	go vet ./... && go test ./...
build:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o salamey .
mcp:
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o salamey-mcp ./mcp
clean:
	rm -f salamey salamey-mcp
