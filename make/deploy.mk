IMAGE_REGISTRY ?= ghcr.io/viettechno
SHELLCHECK_IMAGE := koalaman/shellcheck:v0.11.0
# Đổi khi mạng không tới được apt.postgresql.org: image đã build sẵn thay cho deploy/pgsql/Dockerfile.
TEST_PGSQL_IMAGE ?=

.PHONY: image-push lint-deploy test-deploy

image-push: ## Build và đẩy ba image của phiên bản TAG=v1.2.3 (cần docker login ghcr.io)
	@echo "$(TAG)" | grep -qE '^v[0-9]+\.[0-9]+\.[0-9]+$$' || { echo "Cách dùng: make image-push TAG=v1.2.3"; exit 1; }
	@test "$$(git rev-parse HEAD)" = "$$(git rev-parse '$(TAG)^{commit}')" && test -z "$$(git status --porcelain)" \
		|| { echo "Checkout đúng tag $(TAG), không có thay đổi dở dang, rồi chạy lại."; exit 1; }
	docker buildx build --platform linux/amd64 --push -t $(IMAGE_REGISTRY)/vietedu-backend:$(TAG) backend
	docker buildx build --platform linux/amd64 --push -t $(IMAGE_REGISTRY)/vietedu-web:$(TAG) web
	docker buildx build --platform linux/amd64 --push -t $(IMAGE_REGISTRY)/vietedu-pgsql:$(TAG) deploy/pgsql

lint-deploy: ## Kiểm tra script triển khai
	docker run --rm -v "$(CURDIR):/repo:ro" -w /repo $(SHELLCHECK_IMAGE) -x -P SCRIPTDIR deploy/scripts/*.sh deploy/test/run.sh

test-deploy: ## Chạy thử cài đặt, cập nhật, sao lưu, khôi phục với kho S3 giả
	docker build -q -t $(IMAGE_REGISTRY)/vietedu-backend:v0.0.1 backend
	docker build -q -t $(IMAGE_REGISTRY)/vietedu-web:v0.0.1 web
	$(if $(TEST_PGSQL_IMAGE),docker tag $(TEST_PGSQL_IMAGE),docker build -q -t) $(IMAGE_REGISTRY)/vietedu-pgsql:v0.0.1 $(if $(TEST_PGSQL_IMAGE),,deploy/pgsql)
	@for name in backend web pgsql; do docker tag $(IMAGE_REGISTRY)/vietedu-$$name:v0.0.1 $(IMAGE_REGISTRY)/vietedu-$$name:v0.0.2; done
	deploy/test/run.sh
