.PHONY: run web web-games web-discord web-tools web-chat build test vet fmt check

# Local dev serves one tool on every host (localhost has no subdomain).
TOOL ?= fitness
run:
	go run ./cmd/home-tools -tool $(TOOL)

# UI dev servers; run `make run TOOL=<same tool>` alongside.
web:        # fitness on http://localhost:5173
	pnpm --dir web dev:fitness

web-games:  # games on http://localhost:5174
	pnpm --dir web dev:games

web-discord:  # Discord settings on http://localhost:5175
	pnpm --dir web dev:discord

web-tools:  # tools home page on http://localhost:5176 (no API needed)
	pnpm --dir web dev:tools

# Chat: run the API with OLLAMA_URL set (go run ./cmd/home-tools -tool chat
# -tools-url <a second server for games/discord/fitness>).
web-chat:  # chat on http://localhost:5177
	pnpm --dir web dev:chat

# Production binary with the UI built in.
build:
	pnpm --dir web build
	go build -tags webembed -o bin/home-tools ./cmd/home-tools

test:
	go test -race ./...

vet:
	go vet ./...

fmt:
	gofmt -w .

# Run before committing.
check: vet test
	test -z "$$(gofmt -l .)"
