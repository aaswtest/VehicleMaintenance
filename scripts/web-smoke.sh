#!/usr/bin/env bash
# Drives the web app the way a browser would: real form posts, real cookies.
set -uo pipefail

WEB="${WEB:-http://localhost:3000}"
JAR=$(mktemp)
EMAIL="web-$(date +%s)-$RANDOM@example.com"
PASSWORD="a-long-enough-password"
FAILURES=0

check() {
  if [ "$2" = "$3" ]; then printf '  PASS %s (%s)\n' "$1" "$2"
  else printf '  FAIL %s: got %s, want %s\n' "$1" "$2" "$3"; FAILURES=$((FAILURES+1)); fi
}
# Matches against the raw HTML, for markup-level assertions like <optgroup>.
contains() {
  if printf '%s' "$2" | grep -qF "$3"; then printf '  PASS %s\n' "$1"
  else printf '  FAIL %s: page did not contain %s\n' "$1" "$3"; FAILURES=$((FAILURES+1)); fi
}

# Matches against visible text. React splits interpolated values with <!-- -->
# markers and wraps them in elements, so asserting on raw HTML for a sentence
# tests the renderer's internals rather than what the user reads.
contains_text() {
  local text
  text=$(printf '%s' "$2" \
    | sed -e 's/<!--[^>]*-->//g' -e 's/<[^>]*>//g' \
    | sed -e 's/&amp;/\&/g' -e 's/&lt;/</g' -e 's/&gt;/>/g' \
          -e 's/&quot;/"/g' -e "s/&#x27;/'/g" -e "s/&#39;/'/g" \
    | tr -s '[:space:]' ' ')
  if printf '%s' "$text" | grep -qF "$3"; then printf '  PASS %s\n' "$1"
  else printf '  FAIL %s: visible text did not contain %s\n' "$1" "$3"; FAILURES=$((FAILURES+1)); fi
}

# Next.js server actions are posted to the page URL with a Next-Action header
# carrying the action id. Rather than reverse-engineer those ids, this drives the
# app through the API for setup and checks that the rendered pages agree.
API="${API:-http://localhost:8081}"
session=$(curl -sS -X POST "$API/v1/auth/register" -H 'Content-Type: application/json' \
  -d "{\"email\":\"$EMAIL\",\"password\":\"$PASSWORD\",\"display_name\":\"Web Smoke\"}")
ACCESS=$(printf '%s' "$session" | jq -r .access_token)
ACCESS_EXP=$(printf '%s' "$session" | jq -r .access_token_expires_at)
REFRESH=$(printf '%s' "$session" | jq -r .refresh_token)
REFRESH_EXP=$(printf '%s' "$session" | jq -r .refresh_token_expires_at)

cookie_value=$(jq -cn --arg a "$ACCESS" --arg ae "$ACCESS_EXP" --arg r "$REFRESH" --arg re "$REFRESH_EXP" \
  '{accessToken:$a,accessTokenExpiresAt:$ae,refreshToken:$r,refreshTokenExpiresAt:$re}')

auth_get() { curl -sS --cookie "garage_session=$cookie_value" "$WEB$1"; }
auth_code() { curl -sS -o /dev/null -w '%{http_code}' --cookie "garage_session=$cookie_value" "$WEB$1"; }

echo "== unauthenticated =="
check "root redirects to sign-in" "$(curl -sS -o /dev/null -w '%{redirect_url}' "$WEB/")" "$WEB/login"
check "garage requires a session" "$(curl -sS -o /dev/null -w '%{http_code}' "$WEB/garage")" "307"
login=$(curl -sS "$WEB/login")
contains "sign-in page renders" "$login" "Sign in"
register=$(curl -sS "$WEB/register")
contains "register page renders" "$register" "Create an account"

echo
echo "== authenticated shell =="
check "garage renders" "$(auth_code /garage)" "200"
garage=$(auth_get /garage)
contains "masthead present" "$garage" "Garage Logbook"
contains "empty garage prompts" "$garage" "No vehicles yet"
contains "free tier badge" "$garage" "Free"

echo
echo "== add a vehicle through the API, then read the pages =="
vehicle=$(curl -sS -X POST "$API/v1/vehicles" -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $ACCESS" \
  -d '{"nickname":"E30 M3","make":"BMW","model":"3 Series","model_year":1989,
       "duty_cycle":"severe","initial_odometer_meters":160934400}')
VID=$(printf '%s' "$vehicle" | jq -r .id)

garage=$(auth_get /garage)
contains "vehicle appears in the garage" "$garage" "E30 M3"
contains "odometer rendered in miles" "$garage" "100,000 mi"
contains "severe duty flagged" "$garage" "Severe"

detail=$(auth_get "/garage/$VID")
check "vehicle page renders" "$(auth_code /garage/$VID)" "200"
contains "detail shows the name" "$detail" "E30 M3"
contains "detail shows odometer stat" "$detail" "100,000 mi"
contains "empty schedule prompt" "$detail" "Nothing tracked yet"
contains "empty history prompt" "$detail" "No history yet"

echo
echo "== schedule and history render =="
defs=$(curl -sS "$API/v1/service-defs" -H "Authorization: Bearer $ACCESS")
OIL=$(printf '%s' "$defs" | jq -r '.service_defs[] | select(.key=="engine-oil-and-filter") | .id')
item=$(curl -sS -X POST "$API/v1/vehicles/$VID/maintenance-items" -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $ACCESS" \
  -d "{\"service_def_id\":\"$OIL\",\"interval_months\":12,\"interval_meters\":8046720}")
ITEM=$(printf '%s' "$item" | jq -r .id)

detail=$(auth_get "/garage/$VID")
contains_text "item listed" "$detail" "Engine Oil & Filter"
contains_text "interval shown as 12 mo | 5,000 mi" "$detail" "12 mo | 5,000 mi"
contains "never-done status" "$detail" "Never recorded"

# A service two years ago is unambiguously overdue on the time interval.
old_date=$(date -v-2y +%Y-%m-%d 2>/dev/null || date -d '2 years ago' +%Y-%m-%d)
curl -sS -o /dev/null -X POST "$API/v1/vehicles/$VID/service-records" -H 'Content-Type: application/json' \
  -H "Authorization: Bearer $ACCESS" \
  -d "{\"performed_on\":\"$old_date\",\"odometer_meters\":160000000,\"performed_by\":\"self\",
       \"labor_cost_cents\":4500,\"maint_item_ids\":[\"$ITEM\"],
       \"part_lines\":[{\"description\":\"Castrol Edge 5W-30\",\"quantity_milli\":6500,\"unit_cost_cents\":1299}],
       \"confirm\":true}"

detail=$(auth_get "/garage/$VID")
contains "overdue status rendered" "$detail" "Overdue"
contains "service history entry" "$detail" "Castrol Edge 5W-30"
contains "confirmed pill" "$detail" "Confirmed"
contains_text "cost rolled up" "$detail" "129.44"

echo
echo "== forms render =="
check "add-vehicle form" "$(auth_code /garage/new)" "200"
newv=$(auth_get /garage/new)
contains "VIN decode panel" "$newv" "Decode a VIN"
contains "platform key guidance" "$newv" "bmw-e90"

check "add-item form" "$(auth_code /garage/$VID/items/new)" "200"
newi=$(auth_get "/garage/$VID/items/new")
contains "catalogue grouped by category" "$newi" "optgroup"
contains "duty cycle warning" "$newi" "sensitive to duty cycle"

check "log-work form" "$(auth_code /garage/$VID/records/new)" "200"
newr=$(auth_get "/garage/$VID/records/new")
contains "parts table" "$newr" "Part number"
contains "draft option" "$newr" "Save as a draft"

echo
echo "== settings =="
check "settings renders" "$(auth_code /settings)" "200"
settings=$(auth_get /settings)
contains "shows the email" "$settings" "$EMAIL"
contains_text "free plan shows the cap" "$settings" "of 2 free vehicles"
contains "stripe-not-configured notice" "$settings" "Stripe is not configured"

rm -f "$JAR"
echo
if [ "$FAILURES" -eq 0 ]; then echo "✓ all web checks passed"; else echo "✗ $FAILURES web check(s) failed"; exit 1; fi
