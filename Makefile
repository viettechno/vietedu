.DEFAULT_GOAL := help
.PHONY: help up down reset db run migrate test test-integration lint fmt

.env:
	cp .env.example .env

help: ## Liệt kê các lệnh
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

up: .env ## Chạy PostgreSQL và backend bằng Docker
	docker compose up -d --build --wait

down: ## Dừng, giữ dữ liệu
	docker compose down

reset: ## Dừng và XÓA dữ liệu ở máy dev
	docker compose down -v

db: .env ## Chỉ chạy PostgreSQL
	docker compose up -d --wait pgsql

run: db ## Chạy backend ngoài Docker
	set -a; . ./.env; set +a; cd backend && go run ./cmd/server

migrate: db ## Chạy migration rồi thoát
	set -a; . ./.env; set +a; cd backend && go run ./cmd/server migrate

test: ## Kiểm thử nhanh, không cần Docker
	cd backend && go test -race ./...

test-integration: ## Mọi kiểm thử, kể cả trên PostgreSQL thật (cần Docker)
	cd backend && go test -race -tags=integration ./...

lint: ## golangci-lint
	cd backend && golangci-lint run ./...

fmt: ## Định dạng code Go
	cd backend && golangci-lint fmt ./...
