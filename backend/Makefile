.PHONY: run build tidy test setup snapshot

# Load backend/.env for make targets (token, port, etc.)
ifneq (,$(wildcard .env))
include .env
export
endif

setup:
	@test -f .env || cp .env.example .env
	@echo "Edit backend/.env and set GITHUB_TOKEN=ghp_your_token"

run: setup
	go run ./cmd/server

build:
	go build -o bin/server ./cmd/server

# Render the API into static JSON for the StaticVersion (GitHub Pages) build.
# LIMIT=3 snapshots only the first few repositories for a quick local check.
snapshot: setup
	go run ./cmd/snapshot -out ../frontend/dist $(if $(LIMIT),-limit $(LIMIT))

tidy:
	go mod tidy

test:
	go test ./...
