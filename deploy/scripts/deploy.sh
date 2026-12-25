#!/usr/bin/env bash
# Chạy hoặc cập nhật hệ thống. Chạy lại bao nhiêu lần cũng được.
#   make deploy                 phiên bản của tag Git đang checkout
#   make deploy TAG=v1.2.3      chỉ định phiên bản
# SKIP_BACKUP=1: bỏ mọi bước đụng tới kho sao lưu, chỉ dùng khi kho đang hỏng mà cần sửa lỗi gấp.
set -euo pipefail
umask 077
. "$(dirname "$0")/lib.sh"

require_env
tag="${TAG:-$(git describe --exact-match --tags HEAD 2>/dev/null || true)}"
[[ "$tag" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] \
  || die "Chỉ chạy phiên bản phát hành dạng v1.2.3. Checkout tag trước (git checkout v1.2.3) hoặc thêm TAG=v1.2.3."

# Bản gần nhất đã cập nhật trọn vẹn. TAG thì đổi ngay từ đầu, nên có thể là một bản cập nhật dở.
previous="$(env_value LAST_GOOD_TAG)"
export TAG="$tag"
docker compose config --quiet

echo "▶ Cập nhật ${previous:-(chưa có)} → $tag"
if [[ "${SKIP_PULL:-}" != 1 ]]; then
  docker compose --profile migrate pull --quiet || die "Không tải được image $tag. Chưa thay đổi gì."
fi

finished=
on_exit() {
  [[ -n "$finished" ]] || echo "✗ Cập nhật dừng giữa chừng. Sửa lỗi ở trên rồi chạy lại make deploy.${previous:+ Quay lại bản cũ: git checkout $previous && make deploy}" >&2
}
trap on_exit EXIT
save_env TAG "$tag"

# Chạy lại container trước, để mọi bước sau dùng giá trị mới nhất trong .env.
echo "▶ PostgreSQL"
docker compose up -d --wait pgsql
sync_owner_password

if [[ "${SKIP_BACKUP:-}" != 1 ]]; then
  echo "▶ Sao lưu trước khi cập nhật"
  if ! pgbackrest stanza-create; then
    die "Kho sao lưu không nhận database này. Nếu đây là máy dựng lại sau sự cố thì chạy make restore. Nếu không, kiểm tra các dòng BACKUP_ trong .env. Cần cập nhật gấp thì thêm SKIP_BACKUP=1."
  fi
  # Khi kho vừa được tạo, PostgreSQL có thể chờ tới một phút mới gửi lại WAL.
  pgbackrest --archive-timeout=150 check
  if [[ "$(pgbackrest info --output=json | jq '[.[].backup[]] | length')" == 0 ]]; then
    pgbackrest --type=full backup
  elif [[ "${AFTER_RESTORE:-}" != 1 && "$tag" != "$previous" ]]; then
    pgbackrest --type=incr backup
  fi
fi

echo "▶ Migration"
docker compose run --rm migrate

echo "▶ Ứng dụng"
docker compose up -d --wait --remove-orphans

save_env LAST_GOOD_TAG "$tag"
finished=1
echo "✓ Đang chạy $tag ở https://$(env_value SITE_ADDRESS)"
