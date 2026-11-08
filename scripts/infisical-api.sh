# The Infisical API calls that set up a local Infisical, checked against v0.154.6.
# Sourced by setup-infisical-client.sh and infisical-bootstrap.sh. Needs curl and jq, INFISICAL_API set to the base
# URL without a trailing slash, and set -e in the caller: a failed call prints the response and exits.

infisical_fail() {
  echo "ERROR: $1" >&2
  [ -z "${2:-}" ] || echo "Response: $2" >&2
  exit 1
}

# Prints the response body. On an error status it still prints the body before failing, so callers can show it.
infisical_request() {
  method=$1 path=$2 token=$3 body=${4:-}
  set -- -sS --fail-with-body -X "$method"
  [ -z "$token" ] || set -- "$@" -H "Authorization: Bearer $token"
  [ -z "$body" ] || set -- "$@" -H "Content-Type: application/json" -d "$body"
  curl "$@" "$INFISICAL_API$path"
}

# Prints a field of a JSON response, or fails with the whole response.
infisical_field() {
  value=$(printf '%s' "$1" | jq -r "$2 // empty")
  [ -n "$value" ] || infisical_fail "$3" "$1"
  printf '%s' "$value"
}

infisical_initialized() {
  response=$(infisical_request GET /api/v1/admin/config "") || infisical_fail "couldn't read Infisical's config" "$response"
  [ "$(printf '%s' "$response" | jq -r .config.initialized)" = true ]
}

# Creates the admin user, an organization and an admin identity. Sets INFISICAL_ADMIN_TOKEN and INFISICAL_ORG_ID.
infisical_bootstrap() {
  response=$(infisical_request POST /api/v1/admin/bootstrap "" \
    "$(jq -n --arg email "$1" --arg password "$2" --arg organization "$3" '{$email, $password, $organization}')") \
    || infisical_fail "bootstrap failed" "$response"
  INFISICAL_ADMIN_TOKEN=$(infisical_field "$response" .identity.credentials.token "bootstrap returned no token")
  INFISICAL_ORG_ID=$(infisical_field "$response" .organization.id "bootstrap returned no organization")
}

# Creates a project with the default environments: dev, staging and prod. Sets INFISICAL_PROJECT_ID.
infisical_create_project() {
  response=$(infisical_request POST /api/v1/projects "$INFISICAL_ADMIN_TOKEN" \
    "$(jq -n --arg projectName "$1" '{$projectName}')") \
    || infisical_fail "creating the project failed" "$response"
  INFISICAL_PROJECT_ID=$(infisical_field "$response" .project.id "creating the project returned no ID")
}

# Creates a universal-auth identity with the member role in INFISICAL_PROJECT_ID. That role can create, read,
# edit and delete folders and secrets, which is all the app does. Sets INFISICAL_MACHINE_CLIENT_ID and
# INFISICAL_MACHINE_CLIENT_SECRET.
infisical_create_identity() {
  response=$(infisical_request POST /api/v1/identities "$INFISICAL_ADMIN_TOKEN" \
    "$(jq -n --arg name "$1" --arg organizationId "$INFISICAL_ORG_ID" '{$name, $organizationId}')") \
    || infisical_fail "creating the identity failed" "$response"
  identity_id=$(infisical_field "$response" .identity.id "creating the identity returned no ID")

  response=$(infisical_request POST "/api/v1/auth/universal-auth/identities/$identity_id" "$INFISICAL_ADMIN_TOKEN" '{}') \
    || infisical_fail "adding universal auth to the identity failed" "$response"
  INFISICAL_MACHINE_CLIENT_ID=$(infisical_field "$response" .identityUniversalAuth.clientId "universal auth returned no client ID")

  response=$(infisical_request POST "/api/v1/auth/universal-auth/identities/$identity_id/client-secrets" "$INFISICAL_ADMIN_TOKEN" \
    "$(jq -n --arg description "Created by ${0##*/}" '{$description}')") \
    || infisical_fail "creating the client secret failed" "$response"
  INFISICAL_MACHINE_CLIENT_SECRET=$(infisical_field "$response" .clientSecret "creating the client secret returned no secret")

  response=$(infisical_request POST "/api/v1/projects/$INFISICAL_PROJECT_ID/memberships/identities/$identity_id" "$INFISICAL_ADMIN_TOKEN" \
    '{"roles":[{"role":"member","isTemporary":false}]}') \
    || infisical_fail "adding the identity to the project failed" "$response"
}

# For a call whose refusal is an answer, such as a login or an access check. $1 is curl's output with the HTTP status
# last, as -w '\n%{http_code}' adds it. Succeeds on a 2xx. A 5xx, a timeout (408), a rate limit (429) or no answer
# says nothing either way, so it fails instead of passing for a no. Any other 4xx returns 1: Infisical said no.
infisical_said_yes() {
  status=$(printf '%s' "$1" | tail -n 1)
  case $status in
    2??) return 0 ;;
    408|429) ;;
    4??) return 1 ;;
  esac
  infisical_fail "Infisical couldn't answer (HTTP $status), which is no sign the identity is wrong. Try again." \
    "$(printf '%s' "$1" | sed '$d')"
}

# Succeeds if the client ID and secret log in, and sets INFISICAL_MACHINE_TOKEN. It prints nothing if they don't, so
# callers can use it as an if condition.
infisical_login() {
  response=$(curl -sS -w '\n%{http_code}' -H "Content-Type: application/json" \
    -d "$(jq -n --arg clientId "$1" --arg clientSecret "$2" '{$clientId, $clientSecret}')" \
    "$INFISICAL_API/api/v1/auth/universal-auth/login") || true
  infisical_said_yes "$response" &&
    INFISICAL_MACHINE_TOKEN=$(printf '%s' "$response" | sed '$d' | jq -er .accessToken)
}

# Succeeds if INFISICAL_MACHINE_TOKEN can list the folders in a project's environment, the first call dev's ./clear
# makes there. A login doesn't show this: it succeeds even for an identity with no access to the project. It prints
# nothing if it can't.
infisical_can_use_project() {
  response=$(curl -sS -w '\n%{http_code}' -H "Authorization: Bearer $INFISICAL_MACHINE_TOKEN" \
    "$INFISICAL_API/api/v1/folders?workspaceId=$1&environment=$2") || true
  infisical_said_yes "$response"
}
