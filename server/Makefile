MAKEFLAGS += --no-print-directory

.DEFAULT_GOAL := help

.PHONY: build build-linux build-windows clean fmt help install install-system lint quality run run-demo test uninstall uninstall-system

BINARY_NAME := denali

export BINARY_NAME

help: ## Show available targets
	@echo "denali - Available targets"
	@echo ""
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) \
		| sort \
		| awk 'BEGIN {FS = ":.*## "} {printf "  %-15s %s\n", $$1, $$2}'

build: build-linux build-windows ## Build Linux and Windows binaries

build-linux: ## Build the Linux binary
	@./.make/build-linux.sh

build-windows: ## Cross-compile the Windows Server 2008 R2 binary
	@./.make/build-windows.sh

test: ## Run tests
	@./.make/test.sh

run: ## Build and run the Linux binary using dev/ (pass flags via ARGS="...")
	@ARGS="$(ARGS)" ./.make/run.sh

run-demo: ## Build and run the Linux binary in --demo mode using dev/
	@ARGS="--demo $(ARGS)" ./.make/run.sh

lint: ## Run linter
	@go vet ./...

fmt: ## Format code
	@go fmt ./...

quality: fmt lint ## Run all quality checks

clean: ## Remove build artifacts
	@go clean
	@rm -rf bin/

install: ## Install to ~/.local/bin (requires prior make build)
	@./.make/install.sh

install-system: ## Install to /usr/local/bin (requires prior make build; sudo only for copy)
	@SYSTEM=1 ./.make/install.sh

uninstall: ## Remove from ~/.local/bin (sudo only if needed)
	@./.make/uninstall.sh

uninstall-system: ## Remove from /usr/local/bin (sudo only if needed)
	@SYSTEM=1 ./.make/uninstall.sh
