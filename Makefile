BIN := bin/docforge
GOFLAGS := -p=1 -mod=mod
TESTFLAGS := -p=1 -count=1

build:
	CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS="$(GOFLAGS)" go build -trimpath -ldflags "-s -w" -o $(BIN) ./cmd/docforge

test:
	CGO_ENABLED=0 GOTOOLCHAIN=local GOFLAGS="$(GOFLAGS)" go test $(TESTFLAGS) ./...

vet:
	CGO_ENABLED=0 GOTOOLCHAIN=local go vet ./...

lint:
	CGO_ENABLED=0 GOTOOLCHAIN=local /root/go25bin/golangci-lint run ./...

cross:
	CGO_ENABLED=0 GOTOOLCHAIN=local GOOS=linux GOARCH=arm64 GOFLAGS="$(GOFLAGS)" go build -trimpath -ldflags "-s -w" -o $(BIN)-linux-arm64 ./cmd/docforge
	CGO_ENABLED=0 GOTOOLCHAIN=local GOOS=linux GOARCH=amd64 GOFLAGS="$(GOFLAGS)" go build -trimpath -ldflags "-s -w" -o $(BIN)-linux-amd64 ./cmd/docforge

clean:
	rm -rf bin

.PHONY: build test vet lint cross clean
