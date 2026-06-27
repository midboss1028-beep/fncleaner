APP_NAME := fncleaner
VERSION  := 1.1.0
BUILD_DIR := build
FNPACK ?= fnpack

GO_SRC := ./src/
GO_LDFLAGS := -s -w

.PHONY: all build build-linux-amd64 build-linux-arm64 fpk fpk-x86 fpk-arm fpk-all clean dev test run

all: build

build:
	@echo "Building $(APP_NAME) for local OS..."
	go build -ldflags "$(GO_LDFLAGS)" -o app/$(APP_NAME) $(GO_SRC)
	@echo "Binary: app/$(APP_NAME)"

build-linux-amd64:
	@echo "Building $(APP_NAME) for linux/amd64..."
	mkdir -p app
	rm -rf app/ui
	cp -R ui app/ui
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags "$(GO_LDFLAGS)" -o app/$(APP_NAME) $(GO_SRC)

build-linux-arm64:
	@echo "Building $(APP_NAME) for linux/arm64..."
	mkdir -p app
	rm -rf app/ui
	cp -R ui app/ui
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -ldflags "$(GO_LDFLAGS)" -o app/$(APP_NAME) $(GO_SRC)

clean:
	rm -f app/$(APP_NAME) $(APP_NAME).fpk
	rm -rf $(BUILD_DIR) dist

dev:
	FNCLEANER_PORT=39280 FNCLEANER_DATA_DIR=./data go run $(GO_SRC)

test:
	go build -o /dev/null $(GO_SRC)
	@echo "Build OK"

# .fpk package (requires official fnpack CLI)
fpk: build-linux-amd64
	$(FNPACK) build --directory .

fpk-x86:
	FNPACK=$(FNPACK) ./scripts/package-fpk.sh x86

fpk-arm:
	FNPACK=$(FNPACK) ./scripts/package-fpk.sh arm

fpk-all:
	FNPACK=$(FNPACK) ./scripts/package-fpk.sh all

# Quick local test run
run: build
	FNCLEANER_PORT=39280 FNCLEANER_DATA_DIR=./data ./app/$(APP_NAME)
