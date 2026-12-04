#!/usr/bin/env bash
# Демонстраційний сценарій: реєстрація → вхід → CRUD інцидентів → перевірка захисту JWT.
# Використання: ./scripts/demo.sh [base_url]   (сервер має бути запущений)
set -euo pipefail

API="${1:-http://localhost:8080}/api/v1"
EMAIL="engineer-$RANDOM@company.internal"
PASS="SuperSecretPassword123"
JSON=(-H "Content-Type: application/json")

step() { printf '\n\033[1;36m$ %s\033[0m\n' "$*"; }

step "POST /auth/register  {\"email\":\"$EMAIL\",\"password\":\"***\"}"
curl -si -X POST "$API/auth/register" "${JSON[@]}" -d "{\"email\":\"$EMAIL\",\"password\":\"$PASS\"}"; echo

step "POST /auth/login     (правильний пароль)"
LOGIN=$(curl -s -X POST "$API/auth/login" "${JSON[@]}" -d "{\"email\":\"$EMAIL\",\"password\":\"$PASS\"}")
echo "$LOGIN"
TOKEN=$(sed -E 's/.*"token":"([^"]+)".*/\1/' <<<"$LOGIN")
AUTH=(-H "Authorization: Bearer $TOKEN")

step "POST /auth/login     (невірний пароль)"
curl -si -X POST "$API/auth/login" "${JSON[@]}" -d "{\"email\":\"$EMAIL\",\"password\":\"wrong-password\"}"; echo

step "POST /incidents      (з токеном)"
CREATED=$(curl -s -X POST "$API/incidents" "${JSON[@]}" "${AUTH[@]}" \
  -d '{"title":"Overheating on Gateway-01","description":"Core temperature reached 85C","priority":"critical"}')
echo "$CREATED"
ID=$(sed -E 's/^\{"id":([0-9]+).*/\1/' <<<"$CREATED")

step "POST /incidents      (priority: \"urgent\", порожній опис → 400)"
curl -si -X POST "$API/incidents" "${JSON[@]}" "${AUTH[@]}" -d '{"title":"UPS","description":"","priority":"urgent"}'; echo

step "GET /incidents       (публічний)"
curl -s "$API/incidents"; echo

step "PATCH /incidents/$ID/status  {\"status\":\"in_progress\"}"
curl -si -X PATCH "$API/incidents/$ID/status" "${JSON[@]}" "${AUTH[@]}" -d '{"status":"in_progress"}'; echo

step "GET /incidents/999999 (неіснуючий → 404)"
curl -si "$API/incidents/999999"; echo

step "DELETE /incidents/$ID  (без токена → 401)"
curl -si -X DELETE "$API/incidents/$ID"; echo

step "DELETE /incidents/$ID  (з токеном → 204)"
curl -si -X DELETE "$API/incidents/$ID" "${AUTH[@]}"
