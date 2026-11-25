.PHONY: dev db stop reset web api build gen test lint

db:
	docker compose -f docker-compose.dev.yml up -d

# Stop Postgres and Mailpit; data is kept
stop:
	docker compose -f docker-compose.dev.yml stop

# Remove the dev containers and wipe the database
reset:
	docker compose -f docker-compose.dev.yml down -v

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

# Static binary that runs on any Linux box; set this way so it also works on Windows
build: export CGO_ENABLED=0
build:
	cd web && npm run build
	go build -trimpath -ldflags="-s -w" -o bin/raven ./cmd/raven

test:
	go test -race ./...
	cd web && npm run typecheck

lint:
	go vet ./...
