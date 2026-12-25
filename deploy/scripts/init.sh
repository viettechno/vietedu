#!/usr/bin/env bash
# Tạo .env từ mẫu, mỗi chỗ <generated> hoặc <generated-base64> thành một chuỗi ngẫu nhiên 32 byte.
set -euo pipefail
umask 077
. "$(dirname "$0")/lib.sh"

[[ ! -e .env ]] || die ".env đã có, không ghi đè."

next="$(mktemp .env.XXXXXX)"
while IFS= read -r line; do
  [[ "$line" != *'=<generated>' ]] || line="${line%<generated>}$(openssl rand -hex 32)"
  [[ "$line" != *'=<generated-base64>' ]] || line="${line%<generated-base64>}$(openssl rand -base64 32)"
  printf '%s\n' "$line"
done < .env.example > "$next"
mv "$next" .env

echo "✓ Đã tạo deploy/.env. Điền các chỗ <điền>, rồi cất một bản .env vào kho mật khẩu của nhóm trước khi chạy make deploy."
