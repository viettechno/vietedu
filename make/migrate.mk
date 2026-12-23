# Lùi, đánh dấu và xem phiên bản dùng CLI golang-migrate, chạy qua go run nên không phải cài.
# Database lấy từ MIGRATION_DATABASE_URL trong .env.
define run_migrate
	@set -a; . ./.env; set +a; \
	go run -tags postgres github.com/golang-migrate/migrate/v4/cmd/migrate@$(GOLANG_MIGRATE_VERSION) \
		-path backend/migrations -database "$$MIGRATION_DATABASE_URL" $(1)
endef

.PHONY: migrate-up migrate-down migrate-force migrate-version

migrate-up: docker-up-pgsql ## Chạy migration còn thiếu và tạo tài khoản ứng dụng
	set -a; . ./.env; set +a; cd backend && go run ./cmd/server migrate

migrate-down: docker-up-pgsql ## Lùi N migration ở máy dev, MẤT dữ liệu của các bảng đó (mặc định 1)
	$(call run_migrate,down $(or $(N),1))

migrate-force: docker-up-pgsql ## Đánh dấu VERSION=<n> là đã chạy sạch, không chạy SQL
	@test -n "$(VERSION)" || { echo "Cách dùng: make migrate-force VERSION=<n>"; exit 1; }
	$(call run_migrate,force -- $(VERSION))

migrate-version: docker-up-pgsql ## Xem phiên bản migration hiện tại
	$(call run_migrate,version)
