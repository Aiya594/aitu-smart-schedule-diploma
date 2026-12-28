.PHONY: up test gen migrate seed

up:
	docker compose up -d --wait

test:
	docker compose run --rm --no-deps api go test ./...

gen:
	docker compose run --rm --no-deps gen

migrate:
ifneq ($(wildcard migrations/*.sql),)
	docker compose up -d --wait postgres
	docker compose run --rm api go run github.com/pressly/goose/v3/cmd/goose@v3.24.3 -dir migrations postgres "host=postgres sslmode=disable" up
else
	@echo No SQL migrations found in migrations/
endif

# make seed N=100 LOAD=35 SEED=1; add RESET=1 to delete existing data first.
seed: migrate
	docker compose run --rm api go run ./cmd/datagen -db -streams $(or $(N),100) -load $(or $(LOAD),35) -seed $(or $(SEED),1) $(if $(RESET),-reset)
