DOCKER_COMPOSE := docker compose

# Bản chạy thử có project, cổng và volume riêng, nên không đụng dữ liệu ở máy dev.
SMOKE_BACKEND_PORT  ?= 18090
SMOKE_POSTGRES_PORT ?= 15442
SMOKE_WEB_PORT      ?= 18091
SMOKE_MAILPIT_PORT  ?= 18092
SMOKE_OPS_WEB_PORT  ?= 18094
SMOKE_SMTP_PORT     ?= 11092
SMOKE_COMPOSE := BACKEND_PORT=$(SMOKE_BACKEND_PORT) POSTGRES_PORT=$(SMOKE_POSTGRES_PORT) WEB_PORT=$(SMOKE_WEB_PORT) \
	OPS_WEB_PORT=$(SMOKE_OPS_WEB_PORT) MAILPIT_PORT=$(SMOKE_MAILPIT_PORT) SMTP_PORT=$(SMOKE_SMTP_PORT) $(DOCKER_COMPOSE) -p vietedu-smoke --env-file .env.example

.PHONY: docker-up docker-down docker-clean docker-ps docker-logs-web \
	docker-up-pgsql docker-up-mailpit docker-logs-pgsql docker-shell-pgsql \
	docker-up-backend docker-down-backend docker-logs-backend docker-build-backend create-admin smoke

docker-up: .env ## Chạy PostgreSQL, backend, web và hộp thư giả
	$(DOCKER_COMPOSE) up -d --build --wait

docker-down: .env ## Dừng, giữ dữ liệu
	$(DOCKER_COMPOSE) down

docker-clean: .env ## Dừng và XÓA dữ liệu ở máy dev
	$(DOCKER_COMPOSE) down -v

docker-ps: .env ## Xem các container đang chạy
	$(DOCKER_COMPOSE) ps

docker-up-pgsql: .env ## Chỉ chạy PostgreSQL
	$(DOCKER_COMPOSE) up -d --wait pgsql

docker-up-mailpit: .env ## Chỉ chạy hộp thư giả, xem ở http://127.0.0.1:8092
	$(DOCKER_COMPOSE) up -d --wait mailpit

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

docker-logs-web: .env ## Theo dõi log web
	$(DOCKER_COMPOSE) logs -f web

create-admin: .env ## Tạo quản trị viên nội bộ và in link thiết lập, ví dụ EMAIL=an@example.test NAME="An"
	@test -n "$(EMAIL)" && test -n "$(NAME)" || { echo 'Cách dùng: make create-admin EMAIL=<email> NAME="<tên>"'; exit 1; }
	$(DOCKER_COMPOSE) exec backend /app/server create-admin "$(EMAIL)" "$(NAME)"

smoke: ## Build image, chạy thử cả hệ thống trên database trống rồi xóa
	@trap '$(SMOKE_COMPOSE) down -v --rmi local' EXIT; \
	$(SMOKE_COMPOSE) up -d --build --wait \
		&& curl --fail --silent --show-error http://127.0.0.1:$(SMOKE_WEB_PORT)/ http://127.0.0.1:$(SMOKE_WEB_PORT)/readyz \
			http://127.0.0.1:$(SMOKE_OPS_WEB_PORT)/ http://127.0.0.1:$(SMOKE_OPS_WEB_PORT)/readyz \
		&& $(SMOKE_COMPOSE) exec -T backend /app/server create-admin quan-tri@example.test 'Quản trị' >/dev/null \
		|| { $(SMOKE_COMPOSE) logs; exit 1; }
