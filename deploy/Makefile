.DEFAULT_GOAL := help

# Chạy trên máy chủ, trong thư mục này. Hướng dẫn: docs/vi/van-hanh.md
# Biến gõ sau lệnh (TAG=…, TIME=…) tự được chuyển cho script.

.PHONY: help init deploy backup backup-info health restore restore-drill ps logs psql

help: ## Liệt kê các lệnh
	@awk 'BEGIN {FS = ":.*## "} /^[a-z-]+:.*## / {printf "  %-16s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

init: ## Tạo .env với mật khẩu ngẫu nhiên (không ghi đè)
	@scripts/init.sh

deploy: ## Chạy phiên bản của tag Git đang checkout, hoặc TAG=v1.2.3
	@scripts/deploy.sh

backup: ## Sao lưu ngay. TYPE=incr (mặc định), diff hoặc full
	@scripts/backup.sh $(or $(TYPE),incr)

backup-info: ## Xem các bản sao lưu đang có
	@docker compose exec -T -u postgres pgsql pgbackrest --stanza=vietedu info

health: ## Kiểm tra trang web, sao lưu và đĩa
	@scripts/health-check.sh

restore: ## THAY dữ liệu đang chạy bằng bản sao lưu. TIME='2027-01-20 14:05:00+07' để quay về một thời điểm
	@scripts/restore.sh

restore-drill: ## Khôi phục thử vào một bản sao riêng rồi xóa, không đụng dữ liệu đang chạy
	@scripts/restore-drill.sh

ps: ## Xem các container
	@docker compose ps

logs: ## Theo dõi log. SERVICE=backend để xem một phần
	@docker compose logs -f --tail 100 $(SERVICE)

psql: ## Mở psql bằng tài khoản chủ schema: thấy dữ liệu của MỌI trung tâm
	@docker compose exec -u postgres pgsql psql -U vietedu_owner -d vietedu
