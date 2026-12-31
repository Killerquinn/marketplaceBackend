#!/usr/bin/env bash
# Buys a product in the running Docker setup, the way a browser would, and checks every step.
# Start it first: docker compose up --build -d
set -euo pipefail
cd "$(dirname "$0")/.."

port=$(docker compose port frontend 8080 | cut -d: -f2)
web="http://localhost:$port"
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
email="check-$(date +%s)@example.com"

step() { echo "ok  $1"; }
fail() { echo "FAILED  $1" >&2; exit 1; }
# call METHOD PATH [JSON]: prints the body, fails on an HTTP error
call() {
  curl -sS --fail-with-body -b "$tmp/cookies" -c "$tmp/cookies" -X "$1" -H 'Content-Type: application/json' ${3:+-d "$3"} "$web$2"
}
field() { grep -oE "\"$1\":\"[^\"]+\"" | head -1 | cut -d'"' -f4; }

curl -sS --fail --retry 60 --retry-delay 1 --retry-all-errors -o /dev/null "$web/" 2>/dev/null || fail "the site doesn't answer"
step "the site answers at $web"
curl -sS "$web/orders/any/deep/link" | grep -q '<div id="root">' || fail "SPA fallback"
step "a deep link returns index.html"
[ "$(curl -s -o /dev/null -w '%{http_code}' "$web/api/cart")" = 401 ] || fail "the API isn't behind nginx"
step "nginx sends /api to the backend"
call GET /api/homepage | grep -q '"best_sellers"' || fail "no demo data"
step "the demo data is there"

answer=$(call POST /api/auth/register "{\"email\":\"$email\"}")
code=$(field demo_code <<<"$answer" || true)
where="response (demo mode)"
for _ in $(seq 10); do
  [ -n "$code" ] && break
  where="backend log"
  code=$(docker compose logs --no-log-prefix backend | grep -F "$email" | grep -oE '"code": "[0-9]{6}"' | tail -1 | grep -oE '[0-9]{6}' || true)
  [ -n "$code" ] || sleep 1
done
[ -n "$code" ] || fail "no code in the backend log (is SMTP configured?)"
step "the code is in the $where"
call POST /api/auth/register/verify "{\"email\":\"$email\",\"code\":\"$code\"}" >/dev/null
call GET /api/cart >/dev/null || fail "the session cookie doesn't work"
step "registered and logged in"

offer=$(call GET /api/products/elden-ring-steam-global | field offer_id)
call PUT "/api/cart/items/$offer" '{"quantity":1}' >/dev/null
order=$(call POST /api/orders | field id)
step "order $order placed"
call POST "/api/orders/$order/pay" | grep -qE '"keys":\["[A-Z2-7]{5}-[A-Z2-7]{5}-[A-Z2-7]{5}"\]' || fail "no key after the payment"
step "paid, and the key arrived"
echo "Everything works."
