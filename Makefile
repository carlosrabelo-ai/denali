MAKEFLAGS += --no-print-directory

.DEFAULT_GOAL := help

.PHONY: build build-linux build-windows clean fmt help lint quality run-client run-server run-server-demo test

help: ## Show available targets
	@echo "denali - Available targets"
	@echo ""
	@grep -hE '^[a-zA-Z_-]+:.*## ' $(MAKEFILE_LIST) \
		| sort \
		| awk 'BEGIN {FS = ":.*## "} {printf "  %-15s %s\n", $$1, $$2}'

build: build-linux build-windows ## Build server and client for Linux and Windows

build-linux: ## Build server and client for Linux
	@./server/.make/build-linux.sh
	@./client/.make/build-linux.sh

build-windows: ## Cross-compile server and client for Windows Server 2008 R2
	@./server/.make/build-windows.sh
	@./client/.make/build-windows.sh

test: ## Test server and client
	@./server/.make/test.sh
	@./client/.make/test.sh

fmt: ## Format server and client
	@$(MAKE) -C server fmt
	@$(MAKE) -C client fmt

lint: ## Vet server and client
	@$(MAKE) -C server lint
	@$(MAKE) -C client lint

quality: fmt lint ## Format and vet both components

clean: ## Remove build artifacts
	@$(MAKE) -C server clean
	@$(MAKE) -C client clean

run-server: ## Build and run the Linux server using dev/ (pass flags via ARGS="...")
	@ARGS="$(ARGS)" ./server/.make/run.sh

run-server-demo: ## Build and run the Linux server in --demo mode using dev/
	@ARGS="--demo $(ARGS)" ./server/.make/run.sh

run-client: ## Build and run the Linux client (pass flags via ARGS="...")
	@ARGS="$(ARGS)" ./client/.make/run.sh
