#!/usr/bin/env bash
# Kiểm tra trang web, sao lưu và đĩa, rồi báo kết quả tới HEARTBEAT_URL. Hẹn giờ chạy mỗi 5 phút.
# Máy chủ chết thì không gửi được gì: dịch vụ nhận tín hiệu phải báo khi quá 10 phút không thấy.
set -uo pipefail
. "$(dirname "$0")/lib.sh"

problems=()
port="${HTTPS_PORT:-443}"

# --resolve: gọi thẳng máy này nhưng vẫn kiểm tra chứng chỉ của tên miền.
answers() { curl -fsS --max-time 15 --resolve "$1:$port:127.0.0.1" "https://$1:$port/readyz" >/dev/null 2>&1; }
answers "$(env_value SITE_ADDRESS)" || problems+=("trang web hoặc database không trả lời")
answers "$(env_value OPS_ADDRESS)" || problems+=("trang quản trị nội bộ không trả lời")

# Buộc PostgreSQL đóng một đoạn WAL rồi chờ thấy nó trong kho: chứng minh dữ liệu mới nhất thật sự đã ra ngoài máy.
timeout 120 docker compose exec -T -u postgres pgsql pgbackrest --stanza=vietedu --archive-timeout=60 --log-level-console=off --log-level-stderr=off check >/dev/null 2>&1 \
  || problems+=("nhật ký thay đổi không tới được kho sao lưu")

last="$(timeout 60 docker compose exec -T -u postgres pgsql pgbackrest --stanza=vietedu --log-level-console=off info --output=json 2>/dev/null \
  | jq '[.[].backup[] | select(.error != true) | .timestamp.stop] | max // 0' 2>/dev/null)"
(( $(date +%s) - ${last:-0} < 26 * 3600 )) || problems+=("26 giờ chưa có bản sao lưu mới")

used="$(df --output=pcent "$(docker info -f '{{.DockerRootDir}}' 2>/dev/null || echo /)" 2>/dev/null | tail -n 1 | tr -dc 0-9)"
(( ${used:-100} < 85 )) || problems+=("đĩa đã dùng ${used:-?}%")

[[ ! -e .drill-failed ]] || problems+=("lần diễn tập khôi phục gần nhất bị lỗi")

url="$(env_value HEARTBEAT_URL)"
if [[ ${#problems[@]} -eq 0 ]]; then
  echo "✓ Ổn"
  [[ -z "$url" ]] || curl -fsS --max-time 10 --retry 3 -o /dev/null "$url"
  exit
fi

printf '✗ %s\n' "${problems[@]}" >&2
[[ -z "$url" ]] || printf '%s\n' "${problems[@]}" | curl -fsS --max-time 10 --retry 3 -o /dev/null --data-binary @- "$url/fail"
exit 1
