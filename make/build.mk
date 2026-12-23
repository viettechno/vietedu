.PHONY: build clean

build: ## Build backend vào ./bin/server
	cd backend && go build -o $(CURDIR)/bin/server ./cmd/server

clean: ## Xóa ./bin
	rm -rf bin
