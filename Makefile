.PHONY: up test gen migrate

up:
	docker compose up -d --wait

test:
	docker compose run --rm --no-deps api go test ./...

gen:
	docker compose run --rm --no-deps -v .:/app:rw api go generate ./...

migrate:
ifneq ($(wildcard migrations/*.sql),)
	docker compose up -d --wait postgres
	docker compose run --rm api go run github.com/pressly/goose/v3/cmd/goose@v3.24.3 -dir migrations postgres "host=postgres sslmode=disable" up
else
	@echo No SQL migrations found in migrations/
endif
