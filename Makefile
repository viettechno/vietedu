.DEFAULT_GOAL := help

# Tên lệnh theo vietgara-backend. Chạy từ thư mục gốc của repo.
include make/install.mk
include make/test.mk
include make/lint.mk
include make/web.mk
include make/docs-site.mk
include make/help-site.mk
include make/landing-site.mk
include make/docker.mk
include make/migrate.mk
include make/e2e.mk
include make/build.mk
include make/deploy.mk

.PHONY: help run run-ops check

.env:
	cp .env.example .env

help: ## Liệt kê các lệnh
	@awk 'BEGIN {FS = ":.*## "} /^[a-zA-Z0-9_-]+:.*## / {printf "  %-24s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

run: docker-up-pgsql docker-up-mailpit ## Chạy backend ngoài Docker, dùng .env
	set -a; . ./.env; set +a; cd backend && go run ./cmd/server

run-ops: docker-up-pgsql ## Chạy server của trang quản trị nội bộ ngoài Docker, sau khi make run đã tạo database
	set -a; . ./.env; set +a; export HTTP_ADDR=127.0.0.1:8093 DATABASE_URL="$$OPS_DATABASE_URL" PUBLIC_URL="$$OPS_URL"; \
		cd backend && go run ./cmd/server ops

# Chạy lần lượt, kể cả khi gọi make -j: các bước cùng dùng Docker.
check: ## Mọi kiểm tra mà CI chạy (cần Docker, Go, Node và make e2e-install)
	@$(MAKE) --no-print-directory tidy-check
	@$(MAKE) --no-print-directory lint
	@$(MAKE) --no-print-directory test-integration
	@$(MAKE) --no-print-directory vulncheck
	@$(MAKE) --no-print-directory lint-web test-web build-web api-check
	@$(MAKE) --no-print-directory lint-docs build-docs
	@$(MAKE) --no-print-directory lint-help build-help
	@$(MAKE) --no-print-directory lint-landing build-landing
	@$(MAKE) --no-print-directory smoke
	@$(MAKE) --no-print-directory lint-blackbox lint-e2e traceability
	@$(MAKE) --no-print-directory test-e2e
	@$(MAKE) --no-print-directory lint-deploy test-deploy
	@echo "✓ Đạt mọi kiểm tra của CI"
