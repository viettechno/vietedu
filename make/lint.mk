# Đổi khi mạng chặn vuln.go.dev, ví dụ https://storage.googleapis.com/go-vulndb
VULN_DB ?= https://vuln.go.dev

.PHONY: lint lint-fix fmt tidy-check vulncheck

lint: $(GOLANGCI_LINT) ## golangci-lint, gồm cả kiểm tra định dạng
	cd backend && $(GOLANGCI_LINT) run ./...

lint-fix: $(GOLANGCI_LINT) ## golangci-lint và tự sửa lỗi sửa được
	cd backend && $(GOLANGCI_LINT) run --fix ./...

fmt: $(GOLANGCI_LINT) ## Định dạng code Go
	cd backend && $(GOLANGCI_LINT) fmt ./...

tidy-check: ## Báo lỗi nếu go.mod hoặc go.sum chưa gọn
	cd backend && go mod tidy -diff

vulncheck: ## Tìm lỗ hổng đã biết trong thư viện Go
	cd backend && go run golang.org/x/vuln/cmd/govulncheck@$(GOVULNCHECK_VERSION) -db $(VULN_DB) ./...
