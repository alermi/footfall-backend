# AGENTS.md

go-listen is a multi-tenant Go API for managing cameras and their activity data. Auth is Clerk, each tenant has its own Postgres schema, and secrets live in Infisical. README.md explains where each compose file runs; only `compose-prod.yaml` runs in production.

## Build and test

- Everything builds and runs in Docker. The camera SDK (`external/rssdkadapter`, SWIG and cgo, Linux only) makes `go build` and `go test` fail on the Windows host.
- `make check` runs gofmt and `go vet` in Docker without starting Postgres or Infisical. Run it before `make test`; CI runs it too.
- `make test` runs the short tests against a throwaway Postgres and Infisical. CI runs `make test-race` on every PR to master.
- For tests that need no Postgres or Infisical: `docker compose -f compose-it.yaml run --build --rm --no-deps --entrypoint go alte-listen test -run '^TestName$' ./internal/<pkg>/`
- For one test that needs them, run `make test-down` first, then `docker compose -f compose-it.yaml run --build --rm alte-listen go test -run '^TestName$' ./internal/<pkg>/`. The entrypoint bootstraps Infisical, which only works on a fresh stack, so a second run fails with "Instance has already been set up".
- Run `make` from PowerShell. Git Bash rewrites the container paths in the recipes; if you must use it, prefix `MSYS_NO_PATHCONV=1`.
- `make test` removes a running `make dev` stack in the same folder, and stacks from different folders collide on host ports. Check `docker ps` first.
- Camera tests skip unless `.env` has the `TEST_*` camera variables, so a green run doesn't cover camera code.
- A git worktree has no `.env`, because it's untracked. Copy it from the main checkout. `make dev` and `make prod-sim` also need `postgres-data/` and `postgres-infisical-data/`; copy those only while no stack is running.

## Rules

- Tenant-scoped routes are wrapped in `WithTenantID` (`internal/httpserver/middleware.go`), which checks that the caller can access the tenant through its Clerk org. The exception is `ROUTE_TENANTS_CREATE_ORG`: the tenant has no Clerk org yet, so `WithTenantIDForClerkOrgCreation` instead checks that the user was invited to create one. Either way, handlers get the tenant only from `GetTenantIDFromRequestContext`.
- Tenant data is accessed only inside `TenantStore.WithTenantTx` or `WithTenantTxOnBaseTx`. They point `search_path` at the tenant's schema for that transaction.
- Camera credentials live in Infisical (`TenantSecretsStorage`), not Postgres. A change that writes to both registers a rollback with `internal/compensator` after each step.
- The API reaches the camera SDK only through `internal/cameraproxy`, which runs `camera_proxy_worker` as a subprocess for each call. Only that worker and tests import `internal/rssdkwrapper`.
- `internal/testutils` must not import `internal/service`, `internal/migrator` or anything that imports them. Tests in both packages import `testutils`, so that would be an import cycle.
- Migrations (`internal/migrator/`) must be additive. Prod rolls back by redeploying the previous commit, and goose never runs Down.
- Migrations are `.sql` files named `NNNNN_snake_case.sql`. Create them with `goose -s create <name> sql`, because without `sql` goose writes a Go migration. Go migrations register in goose's global registry, which every provider shares, so they would also run on the other schema domain.
- The Infisical and Redis image versions in `compose-infra.yaml` and `compose-it.yaml` match prod's Coolify services. Change both files and Coolify together.
- Column name constants (`Col<Model><Column>` in `internal/models`) belong to one table. Don't reuse another table's constant because the string value matches; it breaks silently when that column is renamed or retired. Add a constant for the table you are querying.
- Comments explain why the code does something a particular way: a decision, constraint or trade-off the reader couldn't infer. Don't write comments that describe what the code does.
- Tests check the contract, meaning what callers and clients can observe and rely on, so they fail only when that changes. Read effects back through service methods or HTTP responses rather than raw rows, and don't assert the order of a returned list unless the order is part of the contract.
- Test fixtures that write tenant rows (cameras, groupings, links, soft deletes) live in `internal/testutils/records.go`, so every package's tests share one copy. `storage`'s own tests can't import `testutils`, and setup that needs a service, like creating a tenant, stays with its tests.

## Keeping this file true

- A change that makes a statement in this file, README.md or `.coderabbit.yaml` false updates that file in the same PR.
- When you had to discover something an agent would get wrong without being told, add one line here.
