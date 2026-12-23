.PHONY: run-web test-web lint-web fmt-web build-web api api-check

# npm chỉ ghi file này khi cài xong, nên lần cài lỗi giữa chừng sẽ được cài lại.
WEB_DEPS := web/node_modules/.package-lock.json

$(WEB_DEPS): web/package.json web/package-lock.json
	cd web && npm ci && touch node_modules/.package-lock.json

run-web: $(WEB_DEPS) ## Chạy web có tự tải lại, gọi backend ở cổng 8090
	cd web && npm run dev

test-web: $(WEB_DEPS) ## Kiểm thử web
	cd web && npm test

lint-web: $(WEB_DEPS) ## ESLint, định dạng và kiểu TypeScript
	cd web && npm run lint && npm run format:check && npm run typecheck

fmt-web: $(WEB_DEPS) ## Định dạng code web
	cd web && npm run format

build-web: $(WEB_DEPS) ## Build web vào web/dist
	cd web && npm run build

api: $(WEB_DEPS) ## Sinh lại kiểu TypeScript từ api/openapi.yaml
	cd web && npm run generate:api

api-check: $(WEB_DEPS) ## Báo lỗi nếu kiểu TypeScript không khớp api/openapi.yaml
	cd web && npm run check:api
