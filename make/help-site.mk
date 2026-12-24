.PHONY: run-help lint-help build-help

HELP_DEPS := help-site/node_modules/.package-lock.json

$(HELP_DEPS): help-site/package.json help-site/package-lock.json
	cd help-site && npm ci && touch node_modules/.package-lock.json

run-help: $(HELP_DEPS) ## Xem trang hướng dẫn sử dụng ở http://localhost:4321
	cd help-site && npm run dev

lint-help: $(HELP_DEPS) ## Định dạng, kiểu và chữ trên nút trong trang hướng dẫn
	cd help-site && npm run format:check && npm run check && npm run check:content

build-help: $(HELP_DEPS) ## Build trang hướng dẫn, báo lỗi nếu có link hỏng
	cd help-site && npm run build
