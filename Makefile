.PHONY: migrate-up migrate-down migrate-version migrate-create swagger

MIGRATE_NAME ?= new_migration

swagger:
	swag init -g internal/transport/http/server.go

migrate-create:
	migrate create -ext sql -dir migrations -seq $(MIGRATE_NAME)

migrate-up:
	go run cmd/migration/main.go up

migrate-down:
	go run cmd/migration/main.go down

migrate-version:
	go run cmd/migration/main.go version