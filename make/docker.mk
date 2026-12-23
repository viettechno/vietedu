DOCKER_COMPOSE := docker compose

# Bản chạy thử có project, cổng và volume riêng, nên không đụng dữ liệu ở máy dev.
SMOKE_BACKEND_PORT  ?= 18090
SMOKE_POSTGRES_PORT ?= 15442
SMOKE_COMPOSE := BACKEND_PORT=$(SMOKE_BACKEND_PORT) POSTGRES_PORT=$(SMOKE_POSTGRES_PORT) \
	$(DOCKER_COMPOSE) -p vietedu-smoke --env-file .env.example

.PHONY: docker-up docker-down docker-clean docker-ps \
	docker-up-pgsql docker-logs-pgsql docker-shell-pgsql \
	docker-up-backend docker-down-backend docker-logs-backend docker-build-backend smoke

docker-up: .env ## Chạy PostgreSQL và backend
	$(DOCKER_COMPOSE) up -d --build --wait

docker-down: .env ## Dừng, giữ dữ liệu
	$(DOCKER_COMPOSE) down

docker-clean: .env ## Dừng và XÓA dữ liệu ở máy dev
	$(DOCKER_COMPOSE) down -v

docker-ps: .env ## Xem các container đang chạy
	$(DOCKER_COMPOSE) ps

docker-up-pgsql: .env ## Chỉ chạy PostgreSQL
	$(DOCKER_COMPOSE) up -d --wait pgsql

docker-logs-pgsql: .env ## Theo dõi log PostgreSQL
	$(DOCKER_COMPOSE) logs -f pgsql

docker-shell-pgsql: .env ## Mở psql bằng tài khoản chủ schema (không chịu row-level security)
	$(DOCKER_COMPOSE) exec pgsql sh -c 'psql -U "$$POSTGRES_USER" -d "$$POSTGRES_DB"'

docker-up-backend: .env ## Build lại và chạy backend
	$(DOCKER_COMPOSE) up -d --build --wait backend

docker-down-backend: .env ## Dừng backend, ví dụ trước khi make run
	$(DOCKER_COMPOSE) stop backend

docker-logs-backend: .env ## Theo dõi log backend
	$(DOCKER_COMPOSE) logs -f backend

docker-build-backend: .env ## Build image backend
	$(DOCKER_COMPOSE) build backend

smoke: ## Build image, chạy thử cả hệ thống trên database trống rồi xóa
	@trap '$(SMOKE_COMPOSE) down -v --rmi local' EXIT; \
	$(SMOKE_COMPOSE) up -d --build --wait \
		&& curl --fail --silent --show-error http://127.0.0.1:$(SMOKE_BACKEND_PORT)/readyz \
		|| { $(SMOKE_COMPOSE) logs; exit 1; }
