.PHONY: run-docs lint-docs build-docs

# npm chỉ ghi file này khi cài xong, nên lần cài lỗi giữa chừng sẽ được cài lại.
DOCS_DEPS := docs-site/node_modules/.package-lock.json

$(DOCS_DEPS): docs-site/package.json docs-site/package-lock.json
	cd docs-site && npm ci && touch node_modules/.package-lock.json

run-docs: $(DOCS_DEPS) ## Xem trang tài liệu ở http://localhost:4321
	cd docs-site && npm run dev

lint-docs: $(DOCS_DEPS) ## Định dạng và kiểu của trang tài liệu
	cd docs-site && npm run format:check && npm run check

build-docs: $(DOCS_DEPS) ## Build trang tài liệu, báo lỗi nếu có link hỏng
	cd docs-site && npm run build
