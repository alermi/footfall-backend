# footfall-backend

[![Tests](https://github.com/alermi/footfall-backend/actions/workflows/test.yml/badge.svg?branch=master)](https://github.com/alermi/footfall-backend/actions/workflows/test.yml)

footfall-backend is a multi-tenant Go API that collects counts of crossings from IP cameras. For each camera and day it stores hourly counts of `Cross In` and `Cross Out`, for `Person` and `Motion` detection. A camera can be in any number of camera groupings, and a grouping can hold any number of cameras. Clients read the activity of a grouping's cameras through `GET /camera-groupings/{camera_grouping_id}/daily-activity`. [`api/openapi.yaml`](api/openapi.yaml) documents every route, with its parameters, bodies and errors.

## Getting started

You need Git, GNU Make, and Docker Desktop or Docker Engine on Linux, with Compose 2.20 or later and buildx, on one of the [supported platforms](docs/development.md#platforms).

### Run the tests

1. Copy the env template: `cp .env.example .env` works in PowerShell, Git Bash and on Linux. In cmd, use `copy .env.example .env`.
2. Set `CAMERA_SDK=no-rssdk` in `.env` unless you can pull the camera SDK's private image. [Camera SDK](docs/development.md#camera-sdk) explains building with it.
3. Run `make test`.

The tests don't use Clerk, so its values can stay blank. With `CAMERA_SDK=no-rssdk`, the tests that need a real camera connection are skipped.

### Run the dev server

This also needs a Clerk development instance with Organizations turned on, and an organization in it for system admins (see [Design decisions](#design-decisions)).

1. Do steps 1 and 2 of [Run the tests](#run-the-tests).
2. Fill in the Clerk values in `.env`. Its comments say where each one comes from.
3. Run `make setup`. It starts the dev Infisical, sets it up and writes the app's identity to `.env.generated.infisical-client`. It leaves the dev infra running, and running it again changes nothing.
4. Run `make dev`.

With `CAMERA_SDK=no-rssdk`, everything works except connecting to cameras, so the scheduler fetches no new counts.

To rehearse a production deploy, see [Production rehearsal](docs/development.md#production-rehearsal). It needs the SDK image.

## Architecture

```mermaid
flowchart LR
    client["Next.js app<br/>(not in this repo)"]
    api["API<br/>cmd/camera_listen"]
    clerk["Clerk<br/>users and organizations,<br/>one organization per tenant"]
    postgres[("Postgres<br/>one schema per tenant,<br/>plus tenant management")]
    infisical["Infisical<br/>camera credentials,<br/>one folder per tenant"]
    worker["camera_proxy_worker<br/>one process per call"]
    cameras["IP cameras"]
    migrate["db-migrate"]

    client -->|"Clerk session token"| api
    api --> clerk
    api --> postgres
    api --> infisical
    api -->|"credentials over stdin"| worker
    worker -->|"RaySharp SDK"| cameras
    migrate -->|"runs before the app starts"| postgres
```

A request carries a Clerk session token. The API verifies it and gets the user's organizations from Clerk. On tenant routes, `WithTenantID` reads the tenant from the `X-Tenant-ID` header and checks that the user can access that tenant's Clerk organization. System admins pass that check without belonging to the tenant's organization, so they can reach every tenant, even one with no organization yet (see [Design decisions](#design-decisions)). Routes that act on the tenant itself, under `/tenants/{tenant_id}/`, name it in the path instead, and the middleware reads it from the path and ignores the header. The handler then works in that tenant's Postgres schema. `GET /camera-groupings/{camera_grouping_id}/daily-activity` only reads stored counts, so it never contacts a camera.

`POST /tenants/{tenant_id}/organization` doesn't use `WithTenantID`, because the tenant has no Clerk organization yet (see [Design decisions](#design-decisions)). `WithTenantIDForClerkOrgCreation` checks instead that the user was invited to create that tenant's organization.

A scheduler in the API process runs every 10 minutes, for every tenant. It reads the tenant's cameras from Postgres and their credentials from Infisical, then starts one `camera_proxy_worker`. The worker loads the RaySharp SDK, connects to the cameras and returns their counts, and the API stores them in the tenant's schema. Each run covers the last 7 days and today. A day fetched when it is 2 or more days old is marked final and isn't fetched again.

RaySharp is the camera vendor. Its SDK is proprietary software and isn't in this repo. [Getting started](#getting-started) shows how to run without it: the API still runs, and it can't log in to a camera.

## Design decisions

- **The camera SDK runs in a separate process for each call.** It is closed-source C++ reached through SWIG and cgo, and it isn't in this repo. [Getting started](#getting-started) covers a build without it. `internal/cameraproxy` starts `camera_proxy_worker` with `exec.CommandContext` for each fetch, and only that worker loads the SDK. A problem inside the SDK stays out of the API process, the OS reclaims whatever the SDK held when the worker exits, and cancelling the context kills a stuck worker. Credentials go over stdin, so they stay out of process listings.

- **One Postgres schema per tenant.** Tenant tables have no tenant column, so no query has to filter by tenant. Tenant data is reached only inside `TenantStore.WithTenantTx` or `WithTenantTxOnBaseTx`, which point `search_path` at the tenant's schema with `SET LOCAL`. That setting lasts only for the transaction, so a pooled connection can't carry one tenant's path into another request.

- **System admins are the members of one organization.** Clerk's roles apply only inside one organization, so Clerk has no app-wide admin of its own. Instead of a flag on each user, this app reserves one organization as its admin group, the one whose ID is in `SYSTEM_ADMIN_ORG_ID`. Anyone in it, in any role, can create tenants, send the invites that set up a tenant's organization, and reach every tenant. Everyone else reaches only the tenants whose organizations they belong to.

- **A tenant starts without a Clerk organization.** A system admin creates the tenant and invites its first user, and that user creates the organization through `POST /tenants/{tenant_id}/organization`. Until then the tenant exists only in this app, and only system admins can reach it. Clerk counts an organization toward billing only once it has [at least two members](https://clerk.com/docs/guides/organizations/overview), so creating every organization from an admin account would make each one count as soon as its first customer joined. Clerk's [guide on creating organizations for users](https://github.com/clerk/clerk-docs/blob/a397bc5d2c7404ea114e930e9b200fbb8aca17b4/docs/organizations/create-orgs-for-users.mdx) advised against a single admin account for this reason. System admins reach tenants through their own organization instead, and the create-org check refuses anyone already in an organization.

- **Compensating rollbacks instead of one transaction.** Camera credentials live in Infisical, not Postgres, and tenant setup also touches Clerk, so no single transaction can cover those writes. Completed steps register rollbacks with `internal/compensator`, and if a later step fails they run in reverse order. They use `context.WithoutCancel`, so a cancelled request still cleans up.

- **Additive migrations with a gate.** Goose migrations are embedded from `internal/migrator/` and must be additive. Production rolls back by redeploying the previous commit and goose never runs Down, so that commit has to run on the newer schema. `db-migrate` updates the tenant-management schema and then every tenant schema. It must complete before the app starts, so a failed migration leaves nothing serving. `TestSchemaDrift` fails when the GORM models and the migrations disagree.

## API

OpenAPI documentation is a work in progress. Until it's published, the routes are defined in [routes.go](internal/httpserver/routes.go).

## Development

[docs/development.md](docs/development.md) covers the supported platforms, the camera SDK, the env files, the dev Infisical, where each compose file runs, and the production rehearsal.
