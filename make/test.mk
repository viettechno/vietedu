.PHONY: test-unit test-race test-integration

test-unit: ## Kiểm thử nhanh, không cần Docker
	cd backend && go test ./...

test-race: ## Kiểm thử nhanh kèm race detector
	cd backend && go test -race ./...

# -p 2: mỗi package chạy PostgreSQL riêng. Chạy quá nhiều package cùng lúc thì kiểm thử có đo thời gian bị chậm lây.
test-integration: ## Mọi kiểm thử, kể cả trên PostgreSQL thật (cần Docker)
	cd backend && go test -race -p 2 -tags=integration ./...
