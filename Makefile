VERSION := $(shell tr -d '[:space:]' < VERSION)
GOARCH  ?= amd64
DIST    := dist
BIN     := mfthumb

.PHONY: all build test deb rpm packages clean

all: build

test:
	go test -v ./...

build:
	CGO_ENABLED=0 GOOS=linux GOARCH=$(GOARCH) go build -trimpath -ldflags="-s -w" -o $(BIN) .

$(DIST)/$(BIN):
	mkdir -p $(DIST)
	CGO_ENABLED=0 GOOS=linux GOARCH=$(GOARCH) go build -trimpath -ldflags="-s -w" -o $@ .

deb: $(DIST)/$(BIN)
	VERSION=$(VERSION) GOARCH=$(GOARCH) nfpm package --packager deb --config nfpm.yaml --target $(DIST)/

rpm: $(DIST)/$(BIN)
	VERSION=$(VERSION) GOARCH=$(GOARCH) nfpm package --packager rpm --config nfpm.yaml --target $(DIST)/

packages: deb rpm

clean:
	rm -rf $(DIST) $(BIN)
