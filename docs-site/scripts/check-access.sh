#!/usr/bin/env bash
# Creates the Pages project when it is missing, then succeeds only if Cloudflare Access asks for a
# sign-in on both the production address and the preview addresses.
# Needs CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID.
set -euo pipefail

project=$1
api="${CLOUDFLARE_API:-https://api.cloudflare.com/client/v4}/accounts/$CLOUDFLARE_ACCOUNT_ID/pages/projects"
body=$(mktemp)
trap 'rm -f "$body"' EXIT

call() {
  curl -sS --max-time 30 -o "$body" -w '%{http_code}' \
    -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN" -H 'Content-Type: application/json' "$@"
}

fail() {
  echo "::error::$1"
  exit 1
}

status=$(call "$api/$project")
if [ "$status" = 404 ]; then
  status=$(call -X POST "$api" --data "{\"name\":\"$project\",\"production_branch\":\"main\"}")
fi
if [ "$status" != 200 ]; then
  jq -c '.errors' "$body" || true
  fail "Cloudflare trả về HTTP $status cho project $project. Kiểm tra token có quyền Cloudflare Pages: Edit."
fi

# Cloudflare adds a suffix when the plain name is taken, so the address comes from the API.
host=$(jq -er '.result.subdomain' "$body")
echo "Địa chỉ của project: $host"

guarded() {
  local code target
  read -r code target < <(curl -sS --max-time 30 -o /dev/null -w '%{http_code} %{redirect_url}\n' "https://$1/" || true)
  [[ "${code:-}" = 302 && "${target:-}" =~ ^https://[a-z0-9-]+\.cloudflareaccess\.com/ ]]
}

for address in "$host" "access-check.$host"; do
  guarded "$address" || fail "Chưa đăng gì: https://$address chưa có Cloudflare Access đứng trước. Xem docs-site/README.md."
  echo "Access đang khóa $address"
done
