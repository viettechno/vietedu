# Hệ thống để chạy kịch bản kiểm thử (docs/vi/kiem-thu): project, cổng và volume riêng, nên không đụng dữ liệu ở máy dev.
TEST_PROJECT       ?= vietedu-test
TEST_BACKEND_PORT  ?= 18100
TEST_POSTGRES_PORT ?= 15443
TEST_WEB_PORT      ?= 18101
TEST_MAILPIT_PORT  ?= 18102
TEST_OPS_WEB_PORT  ?= 18104
TEST_SMTP_PORT     ?= 11093
TEST_COMPOSE := BACKEND_PORT=$(TEST_BACKEND_PORT) POSTGRES_PORT=$(TEST_POSTGRES_PORT) WEB_PORT=$(TEST_WEB_PORT) \
	OPS_WEB_PORT=$(TEST_OPS_WEB_PORT) MAILPIT_PORT=$(TEST_MAILPIT_PORT) SMTP_PORT=$(TEST_SMTP_PORT) $(DOCKER_COMPOSE) -p $(TEST_PROJECT) --env-file $(CURDIR)/.env.example -f $(CURDIR)/docker-compose.yml
TEST_CREATE_ADMIN := env $(TEST_COMPOSE) exec -T backend /app/server create-admin
TEST_HOST := http://127.0.0.1

# npm chỉ ghi file này khi cài xong, nên lần cài lỗi giữa chừng sẽ được cài lại.
E2E_DEPS := testing/e2e/node_modules/.package-lock.json

.PHONY: test-stack-up test-stack-restart test-stack-down blackbox-test e2e-install e2e-test test-e2e test-e2e-run \
	lint-blackbox lint-e2e fmt-e2e traceability

$(E2E_DEPS): testing/e2e/package.json testing/e2e/package-lock.json
	cd testing/e2e && npm ci && touch node_modules/.package-lock.json

test-stack-up: ## Dựng hệ thống để kiểm thử, hoặc build lại khi code đổi
	$(TEST_COMPOSE) up -d --build --wait

test-stack-restart: ## Khởi động lại backend, để xóa bộ đếm chặn thử quá nhiều lần
	$(TEST_COMPOSE) restart backend ops
	$(TEST_COMPOSE) up -d --no-recreate --wait

test-stack-down: ## Dừng hệ thống để kiểm thử và xóa dữ liệu của nó
	$(TEST_COMPOSE) down -v --rmi local

blackbox-test: ## Chạy kịch bản qua API trên hệ thống đang chạy, chọn bằng RUN=TestPayTooMuch
	cd testing/blackbox && BLACKBOX_API_URL=$(TEST_HOST):$(TEST_BACKEND_PORT) BLACKBOX_WEB_URL=$(TEST_HOST):$(TEST_WEB_PORT) \
		BLACKBOX_OPS_URL=$(TEST_HOST):$(TEST_OPS_WEB_PORT) BLACKBOX_MAILPIT_URL=$(TEST_HOST):$(TEST_MAILPIT_PORT) \
		BLACKBOX_DATABASE_URL="postgres://vietedu_owner:owner_dev@127.0.0.1:$(TEST_POSTGRES_PORT)/vietedu" \
		BLACKBOX_CREATE_ADMIN="$(TEST_CREATE_ADMIN)" go test -count=1 $(if $(RUN),-run '$(RUN)' -v) ./scenarios

e2e-install: $(E2E_DEPS) ## Cài Chromium cho Playwright, một lần
	cd testing/e2e && npx playwright install $(if $(CI),--with-deps) chromium

e2e-test: $(E2E_DEPS) ## Chạy kịch bản trên trình duyệt với hệ thống đang chạy, chọn bằng GREP=E2E-PAY-001
	cd testing/e2e && E2E_API_URL=$(TEST_HOST):$(TEST_BACKEND_PORT) E2E_WEB_URL=$(TEST_HOST):$(TEST_WEB_PORT) \
		E2E_OPS_URL=$(TEST_HOST):$(TEST_OPS_WEB_PORT) E2E_MAILPIT_URL=$(TEST_HOST):$(TEST_MAILPIT_PORT) \
		E2E_CREATE_ADMIN="$(TEST_CREATE_ADMIN)" npx playwright test $(if $(GREP),--grep '$(GREP)')

test-e2e: $(E2E_DEPS) ## Dựng hệ thống trống, chạy mọi kịch bản qua API và trên trình duyệt, rồi xóa
	@$(MAKE) --no-print-directory test-e2e-run TEST_PROJECT=vietedu-e2e TEST_BACKEND_PORT=18110 TEST_POSTGRES_PORT=15453 \
		TEST_WEB_PORT=18111 TEST_MAILPIT_PORT=18112 TEST_OPS_WEB_PORT=18114 TEST_SMTP_PORT=11103

# Project và cổng khác test-stack-up, nên không xóa hệ thống mà người kiểm thử đang dùng.
test-e2e-run:
	@trap '$(TEST_COMPOSE) down -v --rmi local' EXIT; \
	$(TEST_COMPOSE) down -v; \
	$(MAKE) --no-print-directory test-stack-up \
		&& $(MAKE) --no-print-directory blackbox-test \
		&& $(MAKE) --no-print-directory e2e-test \
		|| { $(TEST_COMPOSE) logs --tail 200; exit 1; }

lint-blackbox: $(GOLANGCI_LINT) ## golangci-lint cho bộ kiểm thử blackbox
	cd testing/blackbox && go mod tidy -diff && $(GOLANGCI_LINT) run -c ../../backend/.golangci.yml ./...

lint-e2e: $(E2E_DEPS) ## ESLint, định dạng và kiểu TypeScript của bộ e2e
	cd testing/e2e && npm run lint && npm run format:check && npm run typecheck

fmt-e2e: $(E2E_DEPS) ## Định dạng bộ e2e
	cd testing/e2e && npm run format

traceability: ## Báo lỗi nếu kịch bản, test và tiêu chí nghiệm thu không khớp nhau
	cd testing/blackbox && go test -count=1 ./traceability
