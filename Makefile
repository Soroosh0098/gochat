.PHONY: frontend test build
frontend:
	cd web && npm ci && NEXT_TELEMETRY_DISABLED=1 npm run build
test: frontend
	go test ./...
	go vet ./...
build: frontend
	mkdir -p dist
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/gochat ./cmd/gochat
