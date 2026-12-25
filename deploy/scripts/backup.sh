#!/usr/bin/env bash
# backup.sh <incr|diff|full|scheduled>. scheduled: tác vụ hẹn giờ mỗi đêm, Chủ nhật đầy đủ, ngày khác chỉ phần thay đổi.
set -euo pipefail
. "$(dirname "$0")/lib.sh"

type="${1:-incr}"
if [[ "$type" == scheduled ]]; then
  type="diff"
  [[ "$(TZ=Asia/Ho_Chi_Minh date +%u)" != 7 ]] || type=full
fi
[[ "$type" =~ ^(incr|diff|full)$ ]] || die "TYPE là incr, diff hoặc full."

pgbackrest --log-level-console=info --type="$type" backup
