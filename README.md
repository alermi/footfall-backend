# footfall-backend

[![Tests](https://github.com/alermi/footfall-backend/actions/workflows/test.yml/badge.svg?branch=master)](https://github.com/alermi/footfall-backend/actions/workflows/test.yml)

footfall-backend is a multi-tenant Go API that collects counts of crossings from IP cameras. For each camera and day it stores hourly counts of `Cross In` and `Cross Out`, for `Person` and `Motion` detection. A camera can be in any number of camera groupings, and a grouping can hold any number of cameras. Clients read the activity of a grouping's cameras through `GET /camera-groupings/{camera_grouping_id}/daily-activity`.

## Getting started

### Supported

- Windows 11 with Docker Desktop
- Ubuntu on WSL2 with Docker Desktop's WSL integration, cloned inside the distro
- Ubuntu with Docker Engine

Other Linux distributions, and WSL2 with its own Docker Engine, should work like Ubuntu but haven't been tried; see [Linux and WSL](#linux-and-wsl).

The camera SDK is built for x86-64 only, so Apple Silicon and Windows on ARM can't run a build that includes it. `CAMERA_SDK=no-rssdk` doesn't use that SDK. That build hasn't been tried on ARM.

### Not supported

- A Windows checkout used from WSL through `/mnt/c`: WSL can't read the files `make setup` writes there

### Linux and WSL

On Linux, install Docker Engine by [Docker's instructions](https://docs.docker.com/engine/install/), which include the Compose and buildx plugins. This repo needs Compose 2.20 or later, for `include:`, and a distro's own packages can be older.

On Windows without Docker Desktop, do the same inside a WSL2 distro, and clone and run everything there. Docker's native engine for Windows runs only Windows containers, so it can't run this repo's Linux images.

### Prerequisites

- Git and GNU Make
- Docker Desktop, or Docker Engine on Linux, with Compose 2.20 or later and buildx
- A Clerk development instance with Organizations turned on, and an organization in it for system admins (see [System admins](#system-admins)). Up to two more are optional, one for each dev tenant: a tenant without one is seeded unlinked, so only system admins can reach it. The tests don't use Clerk, so those values can stay blank when you only run the tests

You don't need the camera SDK to build, run, or test the API. You need it to log in to a camera. It isn't in this repo; [Camera SDK](#camera-sdk) explains building with it and without it.

### Steps

1. Copy the env template: `cp .env.example .env` works in PowerShell, Git Bash and on Linux. In cmd, use `copy .env.example .env`.
2. Set `CAMERA_SDK=no-rssdk` in `.env` if you don't have the camera SDK. That builds the app without the private image it would otherwise download, and connecting to a camera fails. If you have access to the private image `ghcr.io/alermi/rssdk`, leave `CAMERA_SDK` blank and run `docker login ghcr.io` with a token that can read it (see [Camera SDK](#camera-sdk)).
3. Fill in the Clerk values in `.env`. Its comments say where each one comes from.
4. Run `make setup`. It starts the dev Infisical, sets it up and writes the app's identity to `.env.generated.infisical-client`. It leaves the dev infra running, and running it again changes nothing.
5. Run `make dev`.

To run the tests and nothing else, stop after step 2 and run `make test`. The Clerk values can stay blank. With `CAMERA_SDK=no-rssdk`, the camera tests are skipped.

## Camera SDK

The app logs in to a camera with the RaySharp SDK. RaySharp is the camera vendor. The SDK is proprietary, so its libraries and headers aren't in this repo. A build that includes it copies them from the private image `ghcr.io/alermi/rssdk`.

- Without access to that image, set `CAMERA_SDK=no-rssdk` in `.env`, as [Getting started](#getting-started) does. The app builds and runs with a stand-in for the SDK: the camera tests are skipped, and adding a camera fails with `camera_connection_failed`. `make check` doesn't need the SDK. `make prod-sim` does, because it builds the production image and that image ships the SDK libraries.

  To run only the tests, copy `.env.example` to `.env`, set `CAMERA_SDK=no-rssdk` in it, and run `make test`. The Clerk values can stay blank, because the tests don't use Clerk.
- With access to the image, run `docker login ghcr.io` once with a classic token that has `read:packages`, and leave `CAMERA_SDK` blank. `make dev`, the test targets, and `make prod-sim` then build with the SDK, and the app can log in to a camera. `make setup` and `make check` don't need it.

## Env files

| File | Holds | Written by | Read by |
|---|---|---|---|
| `.env.example` | The name of every variable `.env` needs, with blank values. Committed. | Whoever adds a variable | You, to make `.env` |
| `.env` | Your Clerk values and the optional settings. | You | `make setup`, `make dev`, `make prod-sim` and the tests |
| `.env.generated.infisical-server` | The local Infisical's keys and admin login. | `make setup` or a `test*` target, if it's missing | The dev and test Infisicals, `make setup` and the tests' bootstrap |
| `.env.generated.infisical-client` | The app's client ID and secret in the dev Infisical, and its project ID. | `make setup` | `make dev`, `make prod-sim` |

All but `.env.example` are untracked, and the generated files are never edited by hand.

## System admins

Clerk's roles apply only inside one organization, so Clerk has no app-wide admin of its own. Instead of a flag on each user, this app reserves one organization as its admin group, the one whose ID is in `SYSTEM_ADMIN_ORG_ID`. Anyone in it, in any role, can create tenants, send the invites that set up a tenant's organization, and reach every tenant. Everyone else reaches only the tenants whose organizations they belong to.

## Dev Infisical

To use its UI, open http://localhost:8080 and log in as `admin@example.com` with the `INFISICAL_BOOTSTRAP_PASSWORD` from `.env.generated.infisical-server`. The first time, open All Projects and choose Join as Admin on `dev-project`. `make setup` creates the project through the bootstrap's admin identity, so your user isn't a member yet. The app keeps one folder per tenant in the project's Development environment.

To start it over, run `docker compose -f compose-infra.yaml down -v --remove-orphans`, then `make setup`. That stops the dev infra whichever target started it and deletes both dev databases, which costs nothing: dev rebuilds its own data on every start. The generated files stay. `make setup` sets up the fresh Infisical with the keys already in `.env.generated.infisical-server`, and replaces `.env.generated.infisical-client`, whose identity was in the deleted data.

Start over the same way when the keys no longer match the data. That happens after deleting `.env.generated.infisical-server`: `make setup` then writes new keys, which can't read data written with the old ones. Then `make setup` and `make dev` stop with `dependency failed to start: container ...-infisical-1 is unhealthy`, and Infisical's log says `Unsupported state or unable to authenticate data`.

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

A request carries a Clerk session token. The API verifies it and gets the user's organizations from Clerk. On tenant routes, `WithTenantID` reads the tenant from the `X-Tenant-ID` header and checks that the user can access that tenant's Clerk organization. System admins pass that check without belonging to the tenant's organization, so they can reach every tenant, even one with no organization yet (see [System admins](#system-admins)). Routes that act on the tenant itself, under `/tenants/{tenant_id}/`, name it in the path instead, and the middleware reads it from the path and ignores the header. The handler then works in that tenant's Postgres schema. `GET /camera-groupings/{camera_grouping_id}/daily-activity` only reads stored counts, so it never contacts a camera.

`POST /tenants/{tenant_id}/organization` doesn't use `WithTenantID`, because the tenant has no Clerk organization yet (see [Design decisions](#design-decisions)). `WithTenantIDForClerkOrgCreation` checks instead that the user was invited to create that tenant's organization.

A scheduler in the API process runs every 10 minutes, for every tenant. It reads the tenant's cameras from Postgres and their credentials from Infisical, then starts one `camera_proxy_worker`. The worker loads the RaySharp SDK, connects to the cameras and returns their counts, and the API stores them in the tenant's schema. Each run covers the last 7 days and today. A day fetched when it is 2 or more days old is marked final and isn't fetched again.

RaySharp is the camera vendor. Its SDK is proprietary software and isn't in this repo. [Getting started](#getting-started) shows how to run without it: the API still runs, and it can't log in to a camera.

## Design decisions

- **The camera SDK runs in a separate process for each call.** It is closed-source C++ reached through SWIG and cgo, and it isn't in this repo. [Getting started](#getting-started) covers a build without it. `internal/cameraproxy` starts `camera_proxy_worker` with `exec.CommandContext` for each fetch or connection check, and only that worker loads the SDK. A problem inside the SDK stays out of the API process, the OS reclaims whatever the SDK held when the worker exits, and cancelling the context kills a stuck worker. Credentials go over stdin, so they stay out of process listings.

- **One Postgres schema per tenant.** Tenant tables have no tenant column, so no query has to filter by tenant. Tenant data is reached only inside `TenantStore.WithTenantTx` or `WithTenantTxOnBaseTx`, which point `search_path` at the tenant's schema with `SET LOCAL`. That setting lasts only for the transaction, so a pooled connection can't carry one tenant's path into another request.

- **A tenant starts without a Clerk organization.** A system admin creates the tenant and invites its first user, and that user creates the organization through `POST /tenants/{tenant_id}/organization`. Until then the tenant exists only in this app, and only system admins can reach it. Clerk counts an organization toward billing only once it has [at least two members](https://clerk.com/docs/guides/organizations/overview), so creating every organization from an admin account would make each one count as soon as its first customer joined. Clerk's [guide on creating organizations for users](https://github.com/clerk/clerk-docs/blob/a397bc5d2c7404ea114e930e9b200fbb8aca17b4/docs/organizations/create-orgs-for-users.mdx) advised against a single admin account for this reason. System admins reach tenants through their own organization instead (see [System admins](#system-admins)), and the create-org check refuses anyone already in an organization.

- **Compensating rollbacks instead of one transaction.** Camera credentials live in Infisical, not Postgres, and tenant setup also touches Clerk, so no single transaction can cover those writes. Completed steps register rollbacks with `internal/compensator`, and if a later step fails they run in reverse order. They use `context.WithoutCancel`, so a cancelled request still cleans up.

- **Additive migrations with a gate.** Goose migrations are embedded from `internal/migrator/` and must be additive. Production rolls back by redeploying the previous commit and goose never runs Down, so that commit has to run on the newer schema. `db-migrate` updates the tenant-management schema and then every tenant schema. It must complete before the app starts, so a failed migration leaves nothing serving. `TestSchemaDrift` fails when the GORM models and the migrations disagree.

## Where each file runs

Only `compose-prod.yaml` runs in production: Coolify deploys it to a Linux VPS. The other compose files are local tooling for developer machines, meaning the setups listed under [Supported](#supported). CI on Ubuntu (GitHub Actions) also runs the ones the table marks.

| File | Purpose | Runs on | Started by |
|---|---|---|---|
| `compose-prod.yaml` | The app (`footfall-backend`) and its migration gate (`db-migrate`). Coolify supplies every variable it lists. | Linux VPS, via Coolify. Also developer machines and CI, for prod-sim. | Coolify, `make prod-sim` |
| `compose-infra.yaml` | Local Postgres, Infisical, Redis and Infisical's Postgres, published on localhost only. Data is kept in the named volumes `postgres-data` and `postgres-infisical-data`, which `down` keeps and `down -v` deletes. Also `setup-infisical-client`, which sets up that Infisical and only `make setup` runs. | Developer machines. Also CI. | `make setup`, `make dev`, `make prod-sim` |
| `compose-dev.yaml` | The app with hot reload (air). Includes `compose-infra.yaml`. | Developer machines | `make dev` |
| `compose-it.yaml` | Integration tests against throwaway Postgres and Infisical, published on localhost only. | Developer machines. Also CI. | `make test` and the other `test*` targets |
| `compose-setup.yaml` | Writes `.env.generated.infisical-server`, the local Infisical's keys and admin login, if it's missing. | Developer machines. Also CI. | `make setup` and the `test*` targets |
| `compose.debug.yaml` | Delve overlay for `compose-it.yaml`. | Developer machines | `make debug-test` |
| `prod-sim.env` | Local addresses and settings for the variables `compose-prod.yaml` requires. The addresses are the infra's service names, since prod-sim runs in the infra's Compose project. | Developer machines. Also CI. | `make prod-sim` |

The passwords in the local files are throwaway credentials for containers that only exist on a developer machine or a CI runner. Real secrets live in `.env`, which is untracked, and in Coolify for production. The local Infisical's keys and logins are generated into untracked files instead; [Env files](#env-files) lists them.

## Production rehearsal

`make prod-sim` runs `compose-prod.yaml`, the file Coolify deploys, unchanged against the local infra, in the same Compose project. It builds the production image, which includes the camera SDK, so it needs access to `ghcr.io/alermi/rssdk`. `make prod-sim-up` starts it without following the logs, and `make prod-sim-down` stops it.

- Dev and prod-sim run one at a time: starting either replaces the other's app.
- `make test` and starting over also remove prod-sim, along with the infra it runs on.
- Variables set in your shell override the env files, as usual for Compose. Don't set the app's variables globally.
