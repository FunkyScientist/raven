.PHONY: dev db web api build gen test lint

db:
	docker compose -f docker-compose.dev.yml up -d

api:
	air -c .air.toml

web:
	cd web && npm run dev

dev: db
	$(MAKE) -j2 api web

gen:
	sqlc generate
	go run ./cmd/raven openapi > internal/admin/openapi.json
	cd web && npm run gen:api

build:
	cd web && npm run build
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/raven ./cmd/raven

test:
	go test -race ./...
	cd web && npm run typecheck

lint:
	go vet ./...
