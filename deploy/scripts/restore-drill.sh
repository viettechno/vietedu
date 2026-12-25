#!/usr/bin/env bash
# Diễn tập: khôi phục bản mới nhất vào một bộ container riêng, chạy backend trên đó, kiểm tra rồi xóa.
# Không đụng hệ thống đang chạy, không ghi vào kho sao lưu, không gửi email. Hẹn giờ chạy mỗi tháng.
set -euo pipefail
umask 077
. "$(dirname "$0")/lib.sh"

require_env
[[ -n "$(env_value TAG)" ]] || die "Chưa có phiên bản nào đang chạy."

export COMPOSE_FILE="${COMPOSE_FILE:-docker-compose.yml}:docker-compose.drill.yml"
export COMPOSE_PROJECT_NAME=vietedu-drill PG_ARCHIVE_MODE=off PG_SHARED_BUFFERS=256MB
# health-check.sh báo động cho tới khi có một lần diễn tập đạt.
finish() {
  local status=$?
  docker compose down -v --remove-orphans >/dev/null 2>&1 || true
  if [[ $status -eq 0 ]]; then rm -f .drill-failed; else touch .drill-failed; fi
  exit $status
}
trap finish EXIT
docker compose down -v --remove-orphans >/dev/null 2>&1

start=$SECONDS
echo "▶ Khôi phục vào bản sao riêng"
# shellcheck disable=SC2016
docker compose run --rm --no-deps -T -u root --entrypoint bash pgsql -euc \
  'install -d -o postgres -g postgres -m 700 "$PGDATA"; exec gosu postgres pgbackrest --stanza=vietedu restore'
docker compose up -d pgsql
wait_recovered

# Chỉ in số đếm, không in dữ liệu.
[[ "$(query 'SELECT dirty FROM public.schema_migrations')" == f ]] || die "Migration trong bản sao lưu dở dang."
echo "  Migration $(query 'SELECT version FROM public.schema_migrations'), $(query 'SELECT count(*) FROM identity.organizations') trung tâm, $(query 'SELECT count(*) FROM learning.students') học sinh"

docker compose up -d --wait backend
docker compose exec -T backend wget -qO- http://127.0.0.1:8080/readyz >/dev/null
echo "✓ Diễn tập đạt: backend chạy được trên dữ liệu khôi phục sau $((SECONDS - start)) giây"
