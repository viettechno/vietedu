---
title: "Kịch bản: toàn hệ thống"
description: "Máy chủ web, dữ liệu rác và màn hình điện thoại."
sidebar:
  label: Toàn hệ thống
  order: 12
---

# Kịch bản: toàn hệ thống

Các yêu cầu chung cho mọi màn hình và mọi API.

### E2E-SYS-001 · Máy chủ web trả đúng trang và header bảo mật

**Ưu tiên:** P1 · **Kiểm tra:** PRD mục 9.1 · **Chạy bằng:** API

**Chuẩn bị:** ứng dụng và trang quản trị nội bộ đang chạy.

**Các bước**

1. Mở một địa chỉ không có thật, ví dụ `/hoc-sinh/khong-co-trang-nay`.
2. Tải một file trong `/assets` của trang đó, và một file `/assets` không có.
3. Gọi `/healthz` và `/readyz`.

**Kết quả mong đợi**

- Bước 1 vẫn mở ứng dụng. Trang có CSP, không cho trang khác nhúng, không cho đoán kiểu file và không lưu bộ đệm.
- File có thật được lưu lâu dài. File không có trả 404, không trả trang HTML.
- Cả hai địa chỉ ở bước 3 báo `ok`.

### E2E-SYS-002 · Dữ liệu rác không làm hỏng server

**Ưu tiên:** P1 · **Kiểm tra:** dữ liệu sai · **Chạy bằng:** API

**Chuẩn bị:** chủ trung tâm đang đăng nhập.

**Các bước**

1. Gọi mọi API của ứng dụng với nội dung rỗng, JSON dở dang, sai kiểu, lồng 10.000 lớp, ký tự hỏng, mã không phải UUID, và `' OR 1=1 --`.

**Kết quả mong đợi**

- Không lần nào trả lỗi 5xx. Câu trả lời đúng dạng trong `api/openapi.yaml`.

### E2E-SYS-003 · Màn hình điện thoại không tràn ngang, nút đủ lớn để bấm

**Ưu tiên:** P2 · **Kiểm tra:** AGENTS.md, phần Web · **Chạy bằng:** Web

**Chuẩn bị:** trung tâm có lớp, học sinh tên dài và học phí. Màn hình rộng 360px.

**Các bước**

1. Mở lần lượt 19 màn hình của chủ trung tâm.

**Kết quả mong đợi**

- Không màn hình nào phải cuộn ngang.
- Mọi nút và ô chọn cao ít nhất 44px.
