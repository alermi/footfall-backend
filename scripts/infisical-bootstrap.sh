#!/bin/sh
set -e

INFISICAL_API="${INFISICAL_URL%/}"
BOOTSTRAP_EMAIL="${INFISICAL_BOOTSTRAP_EMAIL:?INFISICAL_BOOTSTRAP_EMAIL is required}"
BOOTSTRAP_PASSWORD="${INFISICAL_BOOTSTRAP_PASSWORD:?INFISICAL_BOOTSTRAP_PASSWORD is required}"
BOOTSTRAP_ORG="${INFISICAL_BOOTSTRAP_ORG:-ci-org}"

fail() {
  echo "ERROR: $1" >&2
  [ -n "$2" ] && echo "Response: $2" >&2
  exit 1
}

echo "==> Bootstrapping Infisical at $INFISICAL_API"

BOOTSTRAP_RESP=$(curl -s --fail-with-body -X POST \
  -H "Content-Type: application/json" \
  -d "{\"email\":\"$BOOTSTRAP_EMAIL\",\"password\":\"$BOOTSTRAP_PASSWORD\",\"organization\":\"$BOOTSTRAP_ORG\"}" \
  "$INFISICAL_API/api/v1/admin/bootstrap") \
  || fail "bootstrap call failed" "$BOOTSTRAP_RESP"

ADMIN_TOKEN=$(echo "$BOOTSTRAP_RESP" | jq -r '.identity.credentials.token // empty')
[ -n "$ADMIN_TOKEN" ] || fail "bootstrap failed" "$BOOTSTRAP_RESP"

echo "==> Creating project..."

PROJECT_RESP=$(curl -s --fail-with-body -X POST \
  -H "Authorization: Bearer $ADMIN_TOKEN" \
  -H "Content-Type: application/json" \
  -d '{"projectName":"ci-project"}' \
  "$INFISICAL_API/api/v2/workspace") \
  || fail "project creation failed" "$PROJECT_RESP"

PROJECT_ID=$(echo "$PROJECT_RESP" | jq -r '.project.id // empty')
[ -n "$PROJECT_ID" ] || fail "project creation failed" "$PROJECT_RESP"

echo "==> Bootstrap complete (project=$PROJECT_ID)"

export INFISICAL_ACCESS_TOKEN="$ADMIN_TOKEN"
export INFISICAL_PROJECT_ID="$PROJECT_ID"
export INFISICAL_ENVIRONMENT="dev"

exec "$@"
