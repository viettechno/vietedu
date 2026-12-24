.PHONY: run-landing lint-landing build-landing

LANDING_DEPS := landing-site/node_modules/.package-lock.json

$(LANDING_DEPS): landing-site/package.json landing-site/package-lock.json
	cd landing-site && npm ci && touch node_modules/.package-lock.json

run-landing: $(LANDING_DEPS) ## Xem trang giới thiệu ở http://localhost:4321
	cd landing-site && npm run dev

lint-landing: $(LANDING_DEPS) ## Định dạng, kiểu, tên sản phẩm và kiểm thử của trang giới thiệu
	cd landing-site && npm run format:check && npm run check && npm run check:name && npm test

build-landing: $(LANDING_DEPS) ## Build trang giới thiệu, báo lỗi nếu có link hỏng
	cd landing-site && npm run build
