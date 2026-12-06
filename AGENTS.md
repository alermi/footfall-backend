# AGENTS.md

footfall-backend is a multi-tenant Go API for managing cameras and their activity data. Auth is Clerk, each tenant has its own Postgres schema, and secrets live in Infisical. README.md explains where each compose file runs; only `compose-prod.yaml` runs in production.

## Build and test

- Everything builds and runs in Docker. The camera SDK (`external/rssdkadapter`, SWIG and cgo, Linux only) makes `go build` and `go test` fail on the Windows host.
- The SDK's libraries and headers aren't in the repo. The Dockerfile copies them from the private image `ghcr.io/alermi/rssdk`, which `external/rssdkadapter/sdk.Dockerfile` builds. So the `make` targets and plain `docker build` need `docker login ghcr.io` with a token that can read it. Three don't: `make setup` and `make .env.generated.infisical-server`, whose `setup` stage has no SDK, and `docker build --build-context rssdk=<dir>` with a local copy of the SDK (see README.md). CI logs in with the `GHCR_READ_TOKEN` secret, and the Coolify server has its own login.
- To publish a new SDK version, put its files in `external/rssdkadapter/` (Git ignores them there, and so do builds from the repo root), build the image with `docker build -f external/rssdkadapter/sdk.Dockerfile -t ghcr.io/alermi/rssdk:<next> external/rssdkadapter`, push it, and update the tag in the Dockerfile.
- `make setup` sets up the dev Infisical and writes the app's identity there to `.env.generated.infisical-client`. It needs `.env` with `CLERK_SECRET_KEY` and `SYSTEM_ADMIN_ORG_ID`, and running it again changes nothing. `make dev` and `make prod-sim` stop until the file exists.
- `make check` runs gofmt and `go vet` in Docker without starting Postgres or Infisical. Run it before `make test`; CI runs it too.
- `make test` runs the short tests against a throwaway Postgres and Infisical. CI runs `make test-race` on every PR.
- `make setup` and the test targets first create `.env.generated.infisical-server`, the local Infisical's keys and admin login, if it's missing. Never edit it by hand. Deleting it gets new values, but the dev Infisical can't read its old data with them, so start the dev Infisical over first, with the command in README.md. Do it before deleting the file: `compose-infra.yaml` needs it, and some Compose versions check env files on `down`.
- Files that containers write into the repo show their real owner only on Linux, and an owner problem shows only to a non-root user: Docker Desktop shows every file as yours, and root can write anything. CI's `setup` job checks the generated files as the runner's non-root user.
- Compose checks every service's `env_file` when it loads a compose file, on `run` and `up` and, on some versions, `down`. So a file that a command generates can't be required by a service in a file that command loads. That's why the client setup lives in `compose-infra.yaml`, not `compose-setup.yaml` or `compose-dev.yaml`.
- For tests that need no Postgres or Infisical: `docker compose -f compose-it.yaml run --build --rm --no-deps --entrypoint go footfall-backend test -run '^TestName$' ./internal/<pkg>/`. Compose still needs `.env.generated.infisical-server` for it, so on a fresh clone run `make .env.generated.infisical-server` first.
- For one test that needs them, run `make test-down` first, then `docker compose -f compose-it.yaml run --build --rm footfall-backend go test -run '^TestName$' ./internal/<pkg>/`. The entrypoint bootstraps Infisical, which only works on a fresh stack, so a second run fails with "Instance has already been set up".
- On Windows, run `make` from PowerShell. Git Bash rewrites the container paths in the recipes; if you must use it, prefix `MSYS_NO_PATHCONV=1`. On Linux and WSL, any shell works.
- Dev, prod-sim and the tests share one Compose project, named after the folder. So `make test` removes a running `make dev` or prod-sim stack in the same folder, and starting dev or prod-sim replaces the other's app. A `down` without `--remove-orphans` can leave prod-sim's exited `db-migrate` behind, and the next prod-sim start then fails with `network ... not found`. Dev and the tests also share the built `footfall-backend` image's tag, so after `make test`, build before any `up --no-build` of dev, as `make dev` does. Stacks from different folders collide on host ports. Check `docker ps` first.
- Camera tests skip unless `.env` has the `TEST_*` camera variables, so a green run doesn't cover camera code. The dev seed leaves a tenant unlinked when its `CLERK_ORG_*_ID` isn't set in `.env`.
- A git worktree has no `.env` or generated files, because they're untracked. Copy `.env` from the main checkout, then run `make setup`. The worktree's Compose project is named after its folder, so it gets its own volumes and its own dev Infisical.

## Rules

- Tenant-scoped routes are wrapped in `WithTenantID` (`internal/httpserver/middleware.go`), which checks that the caller can access the tenant through its Clerk org. The exception is `ROUTE_TENANT_ORGANIZATION`: the tenant has no Clerk org yet, so `WithTenantIDForClerkOrgCreation` instead checks that the user was invited to create one. Both read the tenant from `X-Tenant-ID`, except on a route whose pattern declares `{tenant_id}`, where they read it from the path and ignore the header. Either way, handlers get the tenant only from `GetTenantIDFromRequestContext`.
- The ID of the resource a request acts on goes in the URL path, never in a request body or query string. IDs that link it to other resources, like `camera_grouping_ids` in `POST /cameras`, stay in the body. Handlers read numeric path IDs with `parseIDPathValue` (`internal/httpserver/utils.go`); the tenant ID comes only from the middleware above.
- Tenant data is accessed only inside `TenantStore.WithTenantTx` or `WithTenantTxOnBaseTx`. They point `search_path` at the tenant's schema for that transaction.
- `.env.example` lists every variable `.env` needs, by name only. A new variable goes in it with a blank value. Never commit a value there, not even a local default.
- Camera credentials live in Infisical (`TenantSecretsStorage`), not Postgres. A change that writes to both registers a rollback with `internal/compensator` after each step.
- The API reaches the camera SDK only through `internal/cameraproxy`, which runs `camera_proxy_worker` as a subprocess for each call. Only that worker and tests import `internal/rssdkwrapper`.
- Never commit the SDK's files (`external/rssdkadapter/bin/`, the `RS*.h` headers). They're proprietary, and the repo is meant to be public.
- `internal/testutils` must not import `internal/service`, `internal/migrator` or anything that imports them. Tests in both packages import `testutils`, so that would be an import cycle.
- Migrations (`internal/migrator/`) must be additive. Prod rolls back by redeploying the previous commit, and goose never runs Down.
- Migrations are `.sql` files named `NNNNN_snake_case.sql`. Create them with `goose -s create <name> sql`, because without `sql` goose writes a Go migration. Go migrations register in goose's global registry, which every provider shares, so they would also run on the other schema domain.
- The Infisical and Redis image versions in `compose-infra.yaml` and `compose-it.yaml` match prod's Coolify services. Change both files and Coolify together.
- The Makefile runs on Windows (GNU Make 3.81, from PowerShell or Git Bash) and on Linux and WSL, including CI. So its recipes can't rely on POSIX-only tools or shell syntax such as `env -u` or `$?`.
- `compose-infra.yaml` and `compose-it.yaml` publish their ports on 127.0.0.1 only; the app's port 3002 is the exception. Containers reach those services by name on a Docker network, as prod-sim does by running in the infra's Compose project, never through published ports or `host.docker.internal`.
- Column name constants (`Col<Model><Column>` in `internal/models`) belong to one table. Don't reuse another table's constant because the string value matches; it breaks silently when that column is renamed or retired. Add a constant for the table you are querying.
- Comments explain why the code does something a particular way: a decision, constraint or trade-off the reader couldn't infer. Don't write comments that describe what the code does.
- Tests check the contract, meaning what callers and clients can observe and rely on, so they fail only when that changes. Read effects back through service methods or HTTP responses rather than raw rows, and don't assert the order of a returned list unless the order is part of the contract.
- Test fixtures that write tenant rows (cameras, groupings, links, soft deletes) live in `internal/testutils/records.go`, so every package's tests share one copy. `storage`'s own tests can't import `testutils`, and setup that needs a service, like creating a tenant, stays with its tests.

## Keeping this file true

- A change that makes a statement in this file, README.md or `.coderabbit.yaml` false updates that file in the same PR.
- When you had to discover something an agent would get wrong without being told, add one line here.
