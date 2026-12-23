.PHONY: run-web test-web lint-web fmt-web build-web api api-check

web/node_modules: web/package.json web/package-lock.json
	cd web && npm ci && touch node_modules

run-web: web/node_modules ## Chạy web có tự tải lại, gọi backend ở cổng 8090
	cd web && npm run dev

test-web: web/node_modules ## Kiểm thử web
	cd web && npm test

lint-web: web/node_modules ## ESLint, định dạng và kiểu TypeScript
	cd web && npm run lint && npm run format:check && npm run typecheck

fmt-web: web/node_modules ## Định dạng code web
	cd web && npm run format

build-web: web/node_modules ## Build web vào web/dist
	cd web && npm run build

api: web/node_modules ## Sinh lại kiểu TypeScript từ api/openapi.yaml
	cd web && npm run generate:api

api-check: web/node_modules ## Báo lỗi nếu kiểu TypeScript không khớp api/openapi.yaml
	cd web && npm run check:api
