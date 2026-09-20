#!/usr/bin/env bash
#
# End-to-end smoke test of the Phase 1 API against a running server.
#
#   docker compose up -d
#   (cd apps/api && go run ./cmd/garage migrate up)
#   (cd apps/api && go run ./cmd/garage api) &
#   ./scripts/smoke.sh
#
# Every request is issued into a variable before being asserted on. Inline
# command substitution inside a quoted argument list silently breaks the quoting
# when the request body itself contains double quotes, which produces checks that
# pass against a malformed request — worse than no check at all.
set -uo pipefail

API="${API:-http://localhost:8081}"
JSON='Content-Type: application/json'
EMAIL="smoke-$(date +%s)-$RANDOM@example.com"
PASSWORD="a-long-enough-password"

FAILURES=0
check() { # check <label> <actual> <expected>
  if [ "$2" = "$3" ]; then
    printf '  \033[32mPASS\033[0m %s (%s)\n' "$1" "$2"
  else
    printf '  \033[31mFAIL\033[0m %s: got %s, want %s\n' "$1" "$2" "$3"
    FAILURES=$((FAILURES + 1))
  fi
}
section() { printf '\n\033[1m%s\033[0m\n' "$1"; }

post()   { curl -sS -X POST   "$API$1" -H "$JSON" -H "$AUTH" -d "$2"; }
patch()  { curl -sS -X PATCH  "$API$1" -H "$JSON" -H "$AUTH" -d "$2"; }
get()    { curl -sS           "$API$1" -H "$AUTH"; }
delete() { curl -sS -X DELETE "$API$1" -H "$AUTH"; }
status() { curl -sS -o /dev/null -w '%{http_code}' "$@"; }

AUTH=""

section "health"
body=$(curl -sS "$API/healthz")
check "healthz" "$(echo "$body" | jq -r .status)" "ok"

section "auth"
body="{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\",\"display_name\":\"Smoke Test\"}"
session=$(curl -sS -X POST "$API/v1/auth/register" -H "$JSON" -d "$body")
TOKEN=$(echo "$session" | jq -r .access_token)
REFRESH=$(echo "$session" | jq -r .refresh_token)
AUTH="Authorization: Bearer $TOKEN"
check "register issues a free-tier session" "$(echo "$session" | jq -r .account.tier)" "free"
check "access token is a JWT" "$(echo "$TOKEN" | awk -F. '{print NF}')" "3"
check "me returns the account" "$(get /v1/me | jq -r .email)" "$EMAIL"
check "unauthenticated request rejected" "$(status "$API/v1/vehicles")" "401"

weak='{"email":"weak@example.com","password":"short"}'
check "short password rejected" "$(status -X POST "$API/v1/auth/register" -H "$JSON" -d "$weak")" "422"

dup="{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\"}"
check "duplicate email rejected" "$(status -X POST "$API/v1/auth/register" -H "$JSON" -d "$dup")" "409"

section "service catalogue"
defs=$(get /v1/service-defs)
check "catalogue is seeded" "$(echo "$defs" | jq '.service_defs | length')" "29"
OIL_DEF=$(echo "$defs" | jq -r '.service_defs[] | select(.key=="engine-oil-and-filter") | .id')
TIRE_DEF=$(echo "$defs" | jq -r '.service_defs[] | select(.key=="tire-rotation") | .id')
check "oil service is first-party" "$(echo "$defs" | jq -r '.service_defs[] | select(.key=="engine-oil-and-filter") | .severe_duty_sensitive')" "true"

section "vehicles"
# 100,000 mi is exactly 160,934,400 m — the round trip the metre storage buys us.
body='{"nickname":"E90 330i","make":"BMW","model":"3 Series","model_year":2007,
       "vin":"WBAVB33587PS12345","duty_cycle":"severe","initial_odometer_meters":160934400}'
v1=$(post /v1/vehicles "$body")
V1_ID=$(echo "$v1" | jq -r .id)
check "vehicle created" "$(echo "$v1" | jq -r .nickname)" "E90 330i"
check "platform key derived from make/model" "$(echo "$v1" | jq -r .platform_key)" "bmw-3-series"
check "starting odometer became a reading" "$(echo "$v1" | jq -r .odometer_meters)" "160934400"

# A VIN-less project car is first class (§01).
v2=$(post /v1/vehicles '{"nickname":"Project Truck","platform_key":"custom-swap"}')
V2_ID=$(echo "$v2" | jq -r .id)
check "VIN-less vehicle accepted" "$(echo "$v2" | jq -r .vin)" "null"

section "derived fields are server-owned"
check "writing odometer_meters rejected" "$(patch "/v1/vehicles/$V1_ID" '{"odometer_meters":999}' | jq -r .error.code)" "derived_field"
check "writing total_cost_cents rejected" "$(patch "/v1/vehicles/$V1_ID" '{"total_cost_cents":1}' | jq -r .error.code)" "derived_field"
check "unknown field rejected" "$(patch "/v1/vehicles/$V1_ID" '{"colour":"red"}' | jq -r .error.code)" "unknown_field"
check "VIN with letter I rejected" "$(patch "/v1/vehicles/$V1_ID" '{"vin":"IIIIIIIIIIIIIIIII"}' | jq -r .error.code)" "validation_failed"

section "free tier limit"
blocked=$(post /v1/vehicles '{"nickname":"Third Car"}')
check "third vehicle blocked" "$(echo "$blocked" | jq -r .error.code)" "free_tier_limit"

checkout=$(post /v1/billing/checkout '')
check "stub checkout unlocks the account" "$(echo "$checkout" | jq -r .stub)" "true"

# Deliberately reuses the SAME access token that was just refused.
#
# The cap is read from the entitlements table, not from the token claim, so
# paying has to take effect immediately — on the real Stripe webhook path the
# grant arrives server-to-server and there is no session to re-issue. An earlier
# version of this test refreshed the token first, which quietly asserted the bug
# instead of catching it.
v3=$(post /v1/vehicles '{"nickname":"Third Car"}')
check "unlock applies without a new token" "$(echo "$v3" | jq -r .nickname)" "Third Car"
check "entitlement is lifetime" "$(get /v1/billing/entitlement | jq -r .tier)" "lifetime"
check "paid tier has no vehicle cap" "$(get /v1/billing/entitlement | jq -r .vehicle_limit)" "null"

# Rotate anyway, so the rest of the suite runs on a fresh token.
refresh_body="{\"refresh_token\":\"$REFRESH\"}"
session=$(curl -sS -X POST "$API/v1/auth/refresh" -H "$JSON" -d "$refresh_body")
TOKEN=$(echo "$session" | jq -r .access_token)
REFRESH_2=$(echo "$session" | jq -r .refresh_token)
AUTH="Authorization: Bearer $TOKEN"
check "refreshed token still authorises" "$(get /v1/billing/entitlement | jq -r .tier)" "lifetime"

section "maintenance items"
body="{\"service_def_id\":\"$OIL_DEF\",\"interval_months\":12,\"interval_meters\":10000000}"
oil=$(post "/v1/vehicles/$V1_ID/maintenance-items" "$body")
OIL_ITEM=$(echo "$oil" | jq -r .id)
check "oil item created as custom" "$(echo "$oil" | jq -r .source)" "custom"
check "last_done starts empty" "$(echo "$oil" | jq -r .last_done_on)" "null"

body="{\"service_def_id\":\"$TIRE_DEF\",\"interval_meters\":10000000}"
tire=$(post "/v1/vehicles/$V1_ID/maintenance-items" "$body")
TIRE_ITEM=$(echo "$tire" | jq -r .id)
check "distance-only item accepted" "$(echo "$tire" | jq -r .interval_months)" "null"

body="{\"service_def_id\":\"$OIL_DEF\"}"
check "item with no interval rejected" "$(post "/v1/vehicles/$V1_ID/maintenance-items" "$body" | jq -r .error.code)" "validation_failed"
body='{"clear_interval_months":true,"clear_interval_meters":true}'
check "clearing both intervals rejected" "$(patch "/v1/maintenance-items/$OIL_ITEM" "$body" | jq -r .error.code)" "validation_failed"

section "service records"
body="{\"performed_on\":\"2026-03-15\",\"odometer_meters\":168000000,\"performed_by\":\"self\",
       \"labor_cost_cents\":0,\"maint_item_ids\":[\"$OIL_ITEM\",\"$TIRE_ITEM\"],
       \"part_lines\":[
         {\"description\":\"Castrol Edge 5W-30\",\"quantity_milli\":6500,\"unit_cost_cents\":1299},
         {\"description\":\"Mann oil filter\",\"part_number\":\"HU 719/7 x\",\"quantity_milli\":1000,\"unit_cost_cents\":1450}
       ],\"confirm\":true}"
rec=$(post "/v1/vehicles/$V1_ID/service-records" "$body")
REC_ID=$(echo "$rec" | jq -r .id)
check "record confirmed on create" "$(echo "$rec" | jq -r .state)" "confirmed"
check "record satisfies two items" "$(echo "$rec" | jq '.maint_item_ids | length')" "2"
# 6.5 x 1299 = 8443.5 -> 8444; plus 1 x 1450 = 9894.
check "total derived from part lines" "$(echo "$rec" | jq -r .total_cost_cents)" "9894"
check "fractional quantity rounds correctly" "$(echo "$rec" | jq -r '.part_lines[] | select(.description|startswith("Castrol")) | .total_cost_cents')" "8444"

check "vehicle odometer advanced" "$(get "/v1/vehicles/$V1_ID" | jq -r .odometer_meters)" "168000000"
items=$(get "/v1/vehicles/$V1_ID/maintenance-items")
check "oil item last_done set" "$(echo "$items" | jq -r ".maintenance_items[] | select(.id==\"$OIL_ITEM\") | .last_done_on")" "2026-03-15"
check "tire item last_done set" "$(echo "$items" | jq -r ".maintenance_items[] | select(.id==\"$TIRE_ITEM\") | .last_done_meters")" "168000000"

section "unconfirm withdraws what the record contributed"
post "/v1/service-records/$REC_ID/unconfirm" '' > /dev/null
check "odometer falls back to prior reading" "$(get "/v1/vehicles/$V1_ID" | jq -r .odometer_meters)" "160934400"
items=$(get "/v1/vehicles/$V1_ID/maintenance-items")
check "last_done cleared" "$(echo "$items" | jq -r ".maintenance_items[] | select(.id==\"$OIL_ITEM\") | .last_done_on")" "null"

post "/v1/service-records/$REC_ID/confirm" '' > /dev/null
check "reconfirm restores odometer" "$(get "/v1/vehicles/$V1_ID" | jq -r .odometer_meters)" "168000000"
check "reconfirm does not duplicate readings" "$(get "/v1/vehicles/$V1_ID/odometer" | jq '.readings | length')" "2"

section "part lines behave like a document"
KEEP=$(echo "$rec" | jq -r '.part_lines[] | select(.description|startswith("Mann")) | .id')
body="{\"part_lines\":[{\"id\":\"$KEEP\",\"description\":\"Mann oil filter\",\"quantity_milli\":1000,\"unit_cost_cents\":1450}]}"
upd=$(patch "/v1/service-records/$REC_ID" "$body")
check "omitted line is deleted" "$(echo "$upd" | jq '.part_lines | length')" "1"
check "total recomputed after deletion" "$(echo "$upd" | jq -r .total_cost_cents)" "1450"

section "tenant isolation"
other_body="{\"email\":\"other-$(date +%s)-$RANDOM@example.com\",\"password\":\"$PASSWORD\"}"
other=$(curl -sS -X POST "$API/v1/auth/register" -H "$JSON" -d "$other_body" | jq -r .access_token)
OTHER_AUTH="Authorization: Bearer $other"
check "other account cannot read the vehicle" "$(status "$API/v1/vehicles/$V1_ID" -H "$OTHER_AUTH")" "404"
check "other account cannot patch the vehicle" "$(status -X PATCH "$API/v1/vehicles/$V1_ID" -H "$JSON" -H "$OTHER_AUTH" -d '{"nickname":"stolen"}')" "404"
check "other account cannot delete the record" "$(status -X DELETE "$API/v1/service-records/$REC_ID" -H "$OTHER_AUTH")" "404"
check "other garage is empty" "$(curl -sS "$API/v1/vehicles" -H "$OTHER_AUTH" | jq '.vehicles | length')" "0"

section "delta sync"
sync=$(get /v1/sync)
check "sync returns all three vehicles" "$(echo "$sync" | jq '.changes.vehicles | length')" "3"
check "sync returns part lines" "$(echo "$sync" | jq '.changes.part_lines | length >= 2')" "true"
CURSOR=$(echo "$sync" | jq -r .cursor)
check "cursor makes the next pull empty" "$(get "/v1/sync?cursor=$CURSOR" | jq '.changes.vehicles | length')" "0"

delete "/v1/vehicles/$V2_ID" > /dev/null
delta=$(get "/v1/sync?cursor=$CURSOR")
check "delete arrives as a tombstone" "$(echo "$delta" | jq -r '.changes.vehicles[0].DeletedAt != null')" "true"
check "deleted vehicle gone from the list" "$(get /v1/vehicles | jq '.vehicles | length')" "2"
check "bad cursor is rejected clearly" "$(get '/v1/sync?cursor=not-a-cursor' | jq -r .error.code)" "invalid_cursor"

section "refresh token rotation"
reuse="{\"refresh_token\":\"$REFRESH\"}"
replayed=$(curl -sS -X POST "$API/v1/auth/refresh" -H "$JSON" -d "$reuse")
check "replayed refresh token rejected" "$(echo "$replayed" | jq -r .error.code)" "unauthorized"
# Replay detection revokes the whole family, so the current token dies too.
current="{\"refresh_token\":\"$REFRESH_2\"}"
after=$(curl -sS -X POST "$API/v1/auth/refresh" -H "$JSON" -d "$current")
check "replay revokes the session family" "$(echo "$after" | jq -r .error.code)" "unauthorized"

echo
if [ "$FAILURES" -eq 0 ]; then
  printf '\033[32m✓ all smoke checks passed\033[0m\n'
else
  printf '\033[31m✗ %d check(s) failed\033[0m\n' "$FAILURES"
  exit 1
fi
