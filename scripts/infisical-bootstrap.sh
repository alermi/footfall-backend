#!/bin/sh
set -eu

. "$(dirname "$0")/infisical-api.sh"

INFISICAL_API="${INFISICAL_URL%/}"

# The test Infisical starts empty on every run, so unlike make setup this always bootstraps and keeps nothing.
# The tests get a member-role identity, as the app has in dev, not the admin token, so a call that role can't
# make fails in the tests too.
echo "==> Bootstrapping Infisical at $INFISICAL_API"
infisical_bootstrap "${INFISICAL_BOOTSTRAP_EMAIL:?}" "${INFISICAL_BOOTSTRAP_PASSWORD:?}" "${INFISICAL_BOOTSTRAP_ORG:-ci-org}"
infisical_create_project ci-project
infisical_create_identity ci-app
echo "==> Bootstrap complete (project=$INFISICAL_PROJECT_ID)"

export INFISICAL_MACHINE_CLIENT_ID INFISICAL_MACHINE_CLIENT_SECRET INFISICAL_PROJECT_ID
export INFISICAL_ENVIRONMENT=dev

exec "$@"
