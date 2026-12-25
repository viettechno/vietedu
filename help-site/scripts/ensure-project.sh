#!/usr/bin/env bash
# Creates the Pages project when it is missing and prints its address.
# Usage: ensure-project.sh <project> [file holding the site address]
# Needs CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID.
set -euo pipefail

project=$1
settings=${2:-help-site/src/product.mjs}
api="${CLOUDFLARE_API:-https://api.cloudflare.com/client/v4}/accounts/$CLOUDFLARE_ACCOUNT_ID/pages/projects"
body=$(mktemp)
trap 'rm -f "$body"' EXIT

call() {
  curl -sS --max-time 30 -o "$body" -w '%{http_code}' \
    -H "Authorization: Bearer $CLOUDFLARE_API_TOKEN" -H 'Content-Type: application/json' "$@"
}

status=$(call "$api/$project")
if [ "$status" = 404 ]; then
  status=$(call -X POST "$api" --data "{\"name\":\"$project\",\"production_branch\":\"main\"}")
fi
if [ "$status" != 200 ]; then
  jq -c '.errors' "$body" || true
  echo "::error::Cloudflare trả về HTTP $status cho project $project. Kiểm tra token có quyền Cloudflare Pages: Edit."
  exit 1
fi

# Cloudflare adds a suffix when the plain name is taken, so the address comes from the API.
host=$(jq -er '.result.subdomain' "$body")
echo "Địa chỉ của project: https://$host"
if [ "$host" != "$project.pages.dev" ]; then
  echo "::warning::Địa chỉ là https://$host, sửa site trong $settings cho đúng."
fi
