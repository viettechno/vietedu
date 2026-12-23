# Công cụ ghim phiên bản, cài vào ./bin để máy dev và CI luôn dùng cùng một bản.
GOLANGCI_LINT_VERSION := v2.15.0
GOVULNCHECK_VERSION   := v1.10.0
GOLANG_MIGRATE_VERSION := v4.20.1

BIN           := $(CURDIR)/bin
GOLANGCI_LINT := $(BIN)/golangci-lint-$(GOLANGCI_LINT_VERSION)

.PHONY: install-golangci-lint

install-golangci-lint: $(GOLANGCI_LINT) ## Cài golangci-lint vào ./bin (make lint tự gọi)

$(GOLANGCI_LINT):
	@mkdir -p $(BIN)
	GOBIN=$(BIN) go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@$(GOLANGCI_LINT_VERSION)
	@mv $(BIN)/golangci-lint $@
