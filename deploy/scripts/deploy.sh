#!/usr/bin/env bash
# Chạy hoặc cập nhật hệ thống. Chạy lại bao nhiêu lần cũng được.
#   make deploy                 phiên bản của tag Git đang checkout
#   make deploy TAG=v1.2.3      chỉ định phiên bản
# SKIP_BACKUP=1: bỏ bước sao lưu trước khi cập nhật, chỉ dùng khi kho sao lưu đang hỏng mà cần sửa lỗi gấp.
set -euo pipefail
umask 077
. "$(dirname "$0")/lib.sh"

require_env
tag="${TAG:-$(git describe --exact-match --tags HEAD 2>/dev/null || true)}"
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] \
  || die "Chỉ chạy phiên bản phát hành dạng v1.2.3. Checkout tag trước (git checkout v1.2.3) hoặc thêm TAG=v1.2.3."

previous="$(env_value TAG)"
export TAG="$tag"
docker compose config --quiet

echo "▶ Cập nhật ${previous:-(chưa có)} → $tag"
if [[ "${SKIP_PULL:-}" != 1 ]]; then
  docker compose --profile migrate pull --quiet || die "Không tải được image $tag. Chưa thay đổi gì."
fi

if [[ -n "$(docker compose ps -q --status running pgsql)" && "${SKIP_BACKUP:-}" != 1 && "${AFTER_RESTORE:-}" != 1 ]]; then
  echo "▶ Sao lưu trước khi cập nhật"
  pgbackrest --type=incr backup || die "Sao lưu lỗi. Chưa thay đổi gì. Cần cập nhật gấp thì thêm SKIP_BACKUP=1."
fi

trap 'echo "✗ Cập nhật dừng giữa chừng. Xem: make ps, make logs.${previous:+ Quay lại bản cũ: git checkout $previous && make deploy}" >&2' ERR
save_env TAG "$tag"

echo "▶ PostgreSQL và kho sao lưu"
docker compose up -d --wait pgsql
if [[ "${SKIP_BACKUP:-}" != 1 ]]; then
  if ! pgbackrest stanza-create; then
    die "Kho sao lưu không nhận database này. Nếu đây là máy dựng lại sau sự cố thì chạy make restore. Nếu là lần đầu, kiểm tra các dòng BACKUP_S3_ trong .env."
  fi
  # Khi kho vừa được tạo, PostgreSQL có thể chờ tới một phút mới gửi lại WAL.
  pgbackrest --archive-timeout=150 check
  if [[ "$(pgbackrest info --output=json | jq '[.[].backup[]] | length')" == 0 ]]; then
    echo "▶ Bản sao lưu đầy đủ đầu tiên"
    pgbackrest --type=full backup
  fi
fi

echo "▶ Migration"
docker compose run --rm migrate

echo "▶ Ứng dụng"
docker compose up -d --wait --remove-orphans

echo "✓ Đang chạy $tag ở https://$(env_value SITE_ADDRESS)"
