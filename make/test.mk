.PHONY: test-unit test-race test-integration

test-unit: ## Kiểm thử nhanh, không cần Docker
	cd backend && go test ./...

test-race: ## Kiểm thử nhanh kèm race detector
	cd backend && go test -race ./...

test-integration: ## Mọi kiểm thử, kể cả trên PostgreSQL thật (cần Docker)
	cd backend && go test -race -tags=integration ./...
