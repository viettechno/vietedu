# Phần chung của các script. Mọi script chạy trong thư mục deploy/.
# shellcheck shell=bash
cd "$(dirname "${BASH_SOURCE[0]}")/.." || exit 1

die() {
  echo "✗ $*" >&2
  exit 1
}

# Đọc một giá trị của .env mà không chạy .env như một script.
env_value() { sed -n "s/^$1=//p" .env | tail -n 1; }

pgbackrest() { docker compose exec -T -u postgres pgsql pgbackrest --stanza=vietedu "$@"; }

query() { docker compose exec -T -u postgres pgsql psql -U vietedu_owner -d vietedu -v ON_ERROR_STOP=1 -Atc "$1"; }

require_env() {
  local names
  [[ -f .env ]] || die "Chưa có deploy/.env. Máy mới tinh: make init. Dựng lại sau sự cố: chép bản .env đã cất vào đây."
  names="$(grep -E '^[A-Z0-9_]+=<' .env | cut -d= -f1 | xargs || true)"
  [[ -z "$names" ]] || die "Còn thiếu giá trị trong .env: $names"
  names="$(grep -oE '^[A-Z0-9_]+=' .env.example | while read -r key; do grep -q "^$key" .env || echo "${key%=}"; done | xargs)"
  [[ -z "$names" ]] || die ".env thiếu cài đặt mới có trong .env.example: $names"
}

# save_env TÊN GIÁ_TRỊ. TAG, phiên bản đang chạy, cũng nằm trong .env để các tác vụ hẹn giờ dùng đúng bản đó.
save_env() {
  local next
  next="$(mktemp .env.XXXXXX)"
  grep -v "^$1=" .env > "$next"
  echo "$1=$2" >> "$next"
  mv "$next" .env
}

# Mật khẩu chủ schema trong database theo đúng .env, kể cả sau khi đổi mật khẩu hay khôi phục bản sao lưu cũ.
sync_owner_password() {
  # Biến trong nháy đơn là của container.
  # shellcheck disable=SC2016
  docker compose exec -T -u postgres pgsql bash -c \
    'psql -q -U vietedu_owner -d vietedu -v ON_ERROR_STOP=1 -v password="$POSTGRES_PASSWORD"' \
    <<<"ALTER ROLE vietedu_owner PASSWORD :'password'"
}

# Chờ PostgreSQL phát lại xong nhật ký sau khi khôi phục.
wait_recovered() {
  local state
  for _ in $(seq 1 7200); do
    state="$(query 'SELECT pg_is_in_recovery()' 2>/dev/null || true)"
    [[ "$state" != f ]] || return 0
    [[ -n "$(docker compose ps -q --status running pgsql)" ]] || break
    sleep 2
  done
  docker compose logs --tail 30 pgsql >&2
  die "PostgreSQL chưa khôi phục xong, xem log ở trên."
}
