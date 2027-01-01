---
title: Phiên bản công nghệ
sidebar:
  label: Phiên bản công nghệ
---

# Phiên bản công nghệ

Lấy theo `vietgara-backend` và `vietgara-infra`, xem ngày 24/12/2026.

| Phần | Phiên bản | Khai báo ở |
| --- | --- | --- |
| Go | 1.27.5 | `backend/go.mod`, `backend/Dockerfile` |
| PostgreSQL | 19.0 | `docker-compose.yml`, `deploy/pgsql/Dockerfile`, `pgtest.Image` (có kiểm thử so hai nơi) |
| pgx | 5.13.0 | `backend/go.mod` |
| golang-migrate | 4.20.1 | `backend/go.mod` |
| testcontainers-go | 0.45.0 | `backend/go.mod` |
| Alpine | 3.24 | `backend/Dockerfile` |
| Node | 26 | `web/Dockerfile`, `.github/workflows/ci.yml` |
| React, Vite, TypeScript, Tailwind CSS | 19.3, 8.4, 6.0, 4.3 | `web/package.json` |
| Astro, Starlight (trang tài liệu, trang hướng dẫn) | 7.5, 0.43 | `docs-site/package.json`, `help-site/package.json` |
| Caddy | 2.11 | `web/Dockerfile` |
| golang.org/x/crypto (argon2id) | 0.58.0 | `backend/go.mod` |
| golang.org/x/text (chuẩn hóa dấu tiếng Việt) | 0.43.0 | `backend/go.mod` |
| excelize (đọc và tạo file Excel) | 2.11.1 | `backend/go.mod` |
| rsc.io/qr (tạo ảnh mã QR) | 0.2.0 | `backend/go.mod` |
| Mailpit (hộp thư giả ở máy dev) | 1.35.1 | `docker-compose.yml` |
| pgBackRest (sao lưu) | từ 2.60.2 | `deploy/pgsql/Dockerfile` |
| Playwright (kiểm thử trên trình duyệt) | 1.63.0 | `testing/e2e/package.json` |
| golangci-lint | 2.15.0 | `make/install.mk` |

## Chưa dùng

Akagi chốt ngày 24/12/2026: bản dùng thử không chạy Redis và Kafka; tác vụ nền dùng PostgreSQL. Khi cần thì lấy theo vietgara:

| Phần | Phiên bản ở vietgara |
| --- | --- |
| Redis | 8 (`redis:8-alpine`) |
| Kafka | 3.9.2 (`apache/kafka:3.9.2`) |
