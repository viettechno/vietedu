#!/usr/bin/env bash
# Thay dữ liệu của máy này bằng bản trong kho sao lưu, rồi chạy lại hệ thống. Dùng được trên máy trống.
#   make restore                                    mới nhất có thể
#   make restore TIME='2027-01-20 14:05:00+07'      đúng lúc đó, ví dụ ngay trước khi xóa nhầm
#   make restore REPO_TIME='2027-01-20 14:05:00+07' đọc kho như lúc đó, khi chính kho bị xóa hay ghi đè (cần bật versioning)
# Dữ liệu cũ được đổi tên và giữ lại trong volume, không xóa.
set -euo pipefail
umask 077
. "$(dirname "$0")/lib.sh"

require_env
tag="${TAG:-$(git describe --exact-match --tags HEAD 2>/dev/null || env_value TAG)}"
[[ -n "$tag" ]] || die "Chưa biết phiên bản cần chạy: thêm TAG=v1.2.3 (bản đang chạy trước sự cố)."
export TAG="$tag"

args=()
for name in TIME REPO_TIME; do
  value="${!name:-}"
  [[ -n "$value" ]] || continue
  [[ "$value" =~ ^20[0-9]{2}-[0-9]{2}-[0-9]{2}\ [0-9]{2}:[0-9]{2}:[0-9]{2}\+07$ ]] || die "$name viết như '2027-01-20 14:05:00+07'."
  if [[ "$name" == TIME ]]; then
    args+=(--type=time "--target=$value" --target-action=promote)
  else
    args+=(--repo=1 "--repo-target-time=$value")
  fi
done

if [[ "${YES:-}" != 1 ]]; then
  echo "Dữ liệu đang chạy trên máy này sẽ được thay bằng bản sao lưu (${TIME:-mới nhất})."
  echo "Máy chủ cũ, nếu còn, phải tắt hẳn: hai máy cùng ghi vào một kho sẽ làm hỏng kho."
  read -r -p "Gõ 'khoi phuc' để tiếp tục: " answer
  [[ "$answer" == 'khoi phuc' ]] || die "Đã dừng, chưa thay đổi gì."
fi

start=$SECONDS
[[ "${SKIP_PULL:-}" == 1 ]] || docker compose --profile migrate pull --quiet
docker compose down

# Chạy bằng root vì thư mục cha của dữ liệu thuộc root; pgBackRest vẫn chạy bằng postgres.
one_off() { docker compose run --rm --no-deps -T -u root --entrypoint "$1" pgsql "${@:2}"; }

# Biến $PGDATA là của container.
# shellcheck disable=SC2016
one_off bash -euc '
  if [ -n "$(ls -A "$PGDATA" 2>/dev/null)" ]; then
    kept="$PGDATA.before-$(date -u +%Y%m%dT%H%M%SZ)"
    mv "$PGDATA" "$kept"
    echo "▶ Dữ liệu cũ giữ ở $kept"
  fi
  install -d -o postgres -g postgres -m 700 "$PGDATA"'

echo "▶ Tải bản sao lưu"
one_off gosu postgres pgbackrest --stanza=vietedu "${args[@]}" restore

echo "▶ Phát lại nhật ký thay đổi"
docker compose up -d pgsql
wait_recovered

# Mật khẩu trong bản sao lưu có thể khác .env hiện tại.
docker compose exec -T -u postgres pgsql bash -c \
  'psql -q -U vietedu_owner -d vietedu -v ON_ERROR_STOP=1 -v password="$POSTGRES_PASSWORD"' \
  <<<"ALTER ROLE vietedu_owner PASSWORD :'password'"

if [[ -n "${REPO_TIME:-}" ]]; then
  # Không ghi tiếp vào chỗ đã bị phá: giữ nguyên để điều tra và để còn khôi phục lại được.
  save_env BACKUP_S3_PATH "/vietedu-$(date -u +%Y%m%d%H%M%S)"
  echo "▶ Từ giờ sao lưu vào thư mục mới $(env_value BACKUP_S3_PATH). Cất lại .env."
fi

echo "✓ Đã khôi phục dữ liệu sau $((SECONDS - start)) giây"
AFTER_RESTORE=1 SKIP_PULL=1 scripts/deploy.sh
echo "✓ Xong sau $((SECONDS - start)) giây"
