#!/usr/bin/env bash
# Chạy thật cả vòng đời của một máy chủ với kho S3 giả: cài mới, sao lưu, cập nhật, xóa nhầm, diễn tập, mất trắng
# máy chủ, kho bị xóa. Không đụng deploy/.env hay dữ liệu dev. Gọi bằng `make test-deploy`.
set -euo pipefail

repo="$(cd "$(dirname "$0")/../.." && pwd)"
work="$(mktemp -d)"
s3=vietedu-deploy-test-s3
export S3_NETWORK=$s3 S3_CERTS="$work/certs"
export COMPOSE_FILE=docker-compose.yml:test/override.yml COMPOSE_PROJECT_NAME=vietedu-deploy-test
export HTTP_PORT="${TEST_HTTP_PORT:-18480}" HTTPS_PORT="${TEST_HTTPS_PORT:-18443}"
export TAG=v0.0.1 SKIP_PULL=1 YES=1
start=$SECONDS

step() { echo; echo "=== [$((SECONDS - start)) giây] $*"; }
fail() { echo "✗ KHÔNG ĐẠT: $*" >&2; exit 1; }
equal() { [[ "$2" == "$3" ]] || fail "$1: mong $2, nhận $3"; echo "✓ $1"; }

cleanup() {
  local status=$?
  if [[ $status -ne 0 && -f "$work/deploy/.env" ]]; then
    (cd "$work/deploy" && docker compose ps -a && docker compose logs --tail 40) || true
  fi
  if [[ -f "$work/deploy/.env" ]]; then (cd "$work/deploy" && docker compose down -v --remove-orphans) >/dev/null 2>&1 || true; fi
  docker rm -fv $s3 >/dev/null 2>&1 || true
  docker network rm $s3 >/dev/null 2>&1 || true
  rm -rf "$work"
  exit $status
}
trap cleanup EXIT

step "Kho S3 giả: HTTPS, giữ phiên bản cũ, khóa xóa"
mkdir -p "$S3_CERTS"
openssl req -x509 -newkey rsa:2048 -nodes -days 2 -subj "/CN=$s3" -addext "subjectAltName=DNS:$s3" \
  -keyout "$S3_CERTS/private.key" -out "$S3_CERTS/public.crt" 2>/dev/null
chmod 755 "$work" "$S3_CERTS"
chmod 644 "$S3_CERTS"/*
docker network create $s3 >/dev/null
docker run -d --name $s3 --network $s3 -v "$S3_CERTS:/certs:ro" \
  -e MINIO_ROOT_USER=test-key -e MINIO_ROOT_PASSWORD=test-secret \
  pgsty/minio:RELEASE.2026-08-04T00-00-00Z server /data --certs-dir /certs >/dev/null
aws() {
  docker run --rm --network $s3 -v "$S3_CERTS:/certs:ro" -e AWS_CA_BUNDLE=/certs/public.crt -e AWS_PAGER= \
    -e AWS_ACCESS_KEY_ID=test-key -e AWS_SECRET_ACCESS_KEY=test-secret -e AWS_DEFAULT_REGION=vn-test \
    amazon/aws-cli:2.36.6 --endpoint-url "https://$s3:9000" "$@"
}
for _ in $(seq 1 30); do aws s3api list-buckets >/dev/null 2>&1 && break; sleep 1; done
aws s3api create-bucket --bucket backup --object-lock-enabled-for-bucket >/dev/null
aws s3api put-object-lock-configuration --bucket backup \
  --object-lock-configuration 'ObjectLockEnabled=Enabled,Rule={DefaultRetention={Mode=COMPLIANCE,Days=1}}'

step "Máy chủ mới"
cp -r "$repo/deploy" "$work/deploy"
cd "$work/deploy"
rm -f .env
make -s init
make -s deploy >"$work/out" 2>&1 && fail "deploy phải dừng khi .env chưa điền đủ"
grep -q 'Còn thiếu giá trị' "$work/out" || fail "phải báo giá trị còn thiếu"
sed -i -e 's/^SITE_ADDRESS=.*/SITE_ADDRESS=localhost/' -e 's/^OPS_ADDRESS=.*/OPS_ADDRESS=ops.localhost/' -e "s/^BACKUP_S3_ENDPOINT=.*/BACKUP_S3_ENDPOINT=$s3/" \
  -e 's/^BACKUP_S3_REGION=.*/BACKUP_S3_REGION=vn-test/' -e 's/^BACKUP_S3_BUCKET=.*/BACKUP_S3_BUCKET=backup/' \
  -e 's/^BACKUP_S3_KEY=.*/BACKUP_S3_KEY=test-key/' -e 's/^BACKUP_S3_SECRET=.*/BACKUP_S3_SECRET=test-secret/' .env
TAG=v0.0.1-2-gabc1234 make -s deploy >/dev/null 2>&1 && fail "deploy phải từ chối bản không phải phát hành"
sed -i 's/^BACKUP_S3_SECRET=.*/BACKUP_S3_SECRET=go-nham/' .env
make -s deploy >"$work/out" 2>&1 && fail "deploy phải dừng khi khóa S3 sai"
sed -i 's/^BACKUP_S3_SECRET=.*/BACKUP_S3_SECRET=test-secret/' .env
make -s deploy # sửa .env rồi chạy lại là được
cp .env "$work/env-da-cat"

# localhost dùng chứng chỉ Caddy tự ký.
docker compose exec -T web cat /data/caddy/pki/authorities/local/root.crt > "$work/caddy.crt"
export CURL_CA_BUNDLE="$work/caddy.crt"
site="https://localhost:$HTTPS_PORT"
api() { curl -sS -o "$work/body" -w '%{http_code}' -H 'Content-Type: application/json' "$site$1" --data "$2"; }
login() { api /v1/auth/login "{\"email\":\"$1@example.test\",\"password\":\"mat-khau-thu-nghiem-1\"}"; }
register() { api /v1/auth/register "{\"email\":\"$1@example.test\",\"password\":\"mat-khau-thu-nghiem-1\",\"display_name\":\"Người thử\"}"; }
sql() { docker compose exec -T -u postgres pgsql psql -U vietedu_owner -d vietedu -v ON_ERROR_STOP=1 -Atqc "$1"; }
now() { TZ=Asia/Ho_Chi_Minh date '+%Y-%m-%d %H:%M:%S+07'; }

equal "Tạo tài khoản qua HTTPS" 201 "$(register mot)"
curl -sSI "$site/" | grep -qi '^strict-transport-security' || fail "thiếu HSTS"
equal "HTTP chuyển sang HTTPS" 308 "$(curl -s -o /dev/null -w '%{http_code}' "http://localhost:$HTTP_PORT/")"
ops="https://ops.localhost:$HTTPS_PORT"
curl -sS --resolve "ops.localhost:$HTTPS_PORT:127.0.0.1" "$ops/" | grep -q 'type="module"' || fail "trang quản trị nội bộ phải mở được"
make -s create-admin EMAIL=admin@example.test NAME='Quản trị thử' 2>/dev/null | grep -q '^https://ops.localhost/' || fail "create-admin phải in link thiết lập"
echo "✓ Trang quản trị nội bộ"
docker compose exec -T ops env | grep -q 'vietedu_owner\|vietedu_server' && fail "ops chỉ được giữ tài khoản database của mình"
docker compose exec -T backend env | grep -q 'vietedu_owner' && fail "backend không được giữ tài khoản chủ schema"
make -s health

step "Cập nhật phiên bản, có dữ liệu mới sau bản sao lưu"
TAG=v0.0.2 make -s deploy
equal "Phiên bản lưu trong .env" v0.0.2 "$(sed -n 's/^LAST_GOOD_TAG=//p' .env)"
equal "Phiên bản các tác vụ hẹn giờ dùng" v0.0.2 "$(sed -n 's/^TAG=//p' .env)"
export TAG=v0.0.2
equal "Tạo tài khoản thứ hai, chỉ có trong WAL" 201 "$(register hai)"
sleep 2; before_mistake="$(now)"; sleep 2
sql 'SET client_min_messages = warning; TRUNCATE identity.users CASCADE'
equal "Xóa nhầm hết tài khoản" 401 "$(login mot)"
sql "SELECT pg_switch_wal()" >/dev/null

step "Quay về ngay trước lúc xóa nhầm"
TIME="$before_mistake" make -s restore
equal "Tài khoản đầu trở lại" 200 "$(login mot)"
equal "Tài khoản thứ hai trở lại" 200 "$(login hai)"
make -s health

step "Khôi phục hỏng giữa chừng thì trả lại dữ liệu cũ"
TIME='2099-01-01 00:00:00+07' make -s restore >"$work/out" 2>&1 && fail "không thể khôi phục tới tương lai"
grep -q 'đã trả về chỗ cũ' "$work/out" || { cat "$work/out"; fail "phải trả dữ liệu cũ về"; }
make -s deploy
equal "Dữ liệu cũ còn nguyên" 200 "$(login hai)"

step "Diễn tập khôi phục, hệ thống vẫn chạy"
make -s restore-drill
equal "Hệ thống chính còn nguyên" 200 "$(login hai)"
equal "Bản diễn tập đã xóa" "" "$(docker volume ls -q --filter label=com.docker.compose.project=vietedu-drill)"

step "Mất trắng máy chủ, dựng lại từ .env đã cất"
equal "Tạo tài khoản thứ ba" 201 "$(register ba)"
make -s health # đợi WAL mới nhất vào kho
docker compose down -v >/dev/null 2>&1
rm .env && cp "$work/env-da-cat" .env
make -s deploy >"$work/out" 2>&1 && fail "database trống không được ghi đè kho sao lưu cũ"
grep -q 'make restore' "$work/out" || { cat "$work/out"; fail "phải chỉ sang make restore"; }
clean=$SECONDS
make -s restore
echo "  Thời gian khôi phục: $((SECONDS - clean)) giây"
docker compose exec -T web cat /data/caddy/pki/authorities/local/root.crt > "$work/caddy.crt"
equal "Tài khoản thứ ba còn" 200 "$(login ba)"
make -s health

step "Kẻ xấu dùng khóa của máy chủ để xóa kho"
sleep 2; before_wipe="$(now)"; sleep 2
aws s3 rm --recursive --only-show-errors s3://backup/
sed -i "s/^POSTGRES_PASSWORD=.*/POSTGRES_PASSWORD=$(openssl rand -hex 32)/" .env
docker compose down -v >/dev/null 2>&1
make -s restore >/dev/null 2>&1 && fail "kho đã bị xóa thì khôi phục thường phải lỗi"
REPO_TIME="$before_wipe" make -s restore
docker compose exec -T web cat /data/caddy/pki/authorities/local/root.crt > "$work/caddy.crt"
equal "Vẫn lấy lại được tài khoản thứ ba" 200 "$(login ba)"
equal "Có bản đầy đủ trong thư mục mới" 1 "$(make -s backup-info | grep -c 'full backup')"

step "Báo động khi kho sao lưu mất kết nối"
make -s health
docker stop $s3 >/dev/null
make -s health >"$work/out" 2>&1 && fail "health phải báo lỗi"
grep -q 'kho sao lưu' "$work/out" || fail "health phải nói rõ là kho sao lưu"
equal "Trang web vẫn chạy khi kho hỏng" 200 "$(login ba)"
make -s restore >"$work/out" 2>&1 && fail "restore phải dừng khi không đọc được kho"
grep -q 'Chưa thay đổi gì' "$work/out" || fail "restore phải dừng trước khi tắt hệ thống"
equal "Khôi phục hỏng không làm sập hệ thống" 200 "$(login ba)"

echo; echo "✓ Đạt mọi bước sau $((SECONDS - start)) giây"
