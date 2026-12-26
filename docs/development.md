# Development

Reference for running footfall-backend locally. The setup steps are in the README's [Getting started](../README.md#getting-started).

## Platforms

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

## Camera SDK

The app logs in to a camera with the RaySharp SDK. RaySharp is the camera vendor. The SDK is proprietary, so its libraries and headers aren't in this repo. A build that includes it copies them from the private image `ghcr.io/alermi/rssdk`.

- Without access to that image, set `CAMERA_SDK=no-rssdk` in `.env`, as [Getting started](../README.md#getting-started) does. The app builds and runs with a stand-in for the SDK: the tests that need a real camera connection are skipped, and fetching a camera's activity fails. `make check` doesn't need the SDK. `make prod-sim` does, because it builds the production image and that image ships the SDK libraries.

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

## Dev Infisical

To use its UI, open http://localhost:8080 and log in as `admin@example.com` with the `INFISICAL_BOOTSTRAP_PASSWORD` from `.env.generated.infisical-server`. The first time, open All Projects and choose Join as Admin on `dev-project`. `make setup` creates the project through the bootstrap's admin identity, so your user isn't a member yet. The app keeps one folder per tenant in the project's Development environment.

To start it over, run `docker compose -f compose-infra.yaml down -v --remove-orphans`, then `make setup`. That stops the dev infra whichever target started it and deletes both dev databases, which costs nothing: dev rebuilds its own data on every start. The generated files stay. `make setup` sets up the fresh Infisical with the keys already in `.env.generated.infisical-server`, and replaces `.env.generated.infisical-client`, whose identity was in the deleted data.

Start over the same way when the keys no longer match the data. That happens after deleting `.env.generated.infisical-server`: `make setup` then writes new keys, which can't read data written with the old ones. Then `make setup` and `make dev` stop with `dependency failed to start: container ...-infisical-1 is unhealthy`, and Infisical's log says `Unsupported state or unable to authenticate data`.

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
| `compose.prod-sim.yaml` | Port overlay for `compose-prod.yaml`, which publishes no port. Publishes the app on localhost only. | Developer machines. Also CI. | `make prod-sim` |
| `prod-sim.env` | Local addresses and settings for the variables `compose-prod.yaml` requires. The addresses are the infra's service names, since prod-sim runs in the infra's Compose project. | Developer machines. Also CI. | `make prod-sim` |

The passwords in the local files are throwaway credentials for containers that only exist on a developer machine or a CI runner. Real secrets live in `.env`, which is untracked, and in Coolify for production. The local Infisical's keys and logins are generated into untracked files instead; [Env files](#env-files) lists them.

## Production rehearsal

`make prod-sim` runs `compose-prod.yaml`, the file Coolify deploys, against the local infra, in the same Compose project. Production publishes no port, so `compose.prod-sim.yaml` adds one, and the app answers at http://localhost:3001. The run builds the production image, which includes the camera SDK, so it needs access to `ghcr.io/alermi/rssdk`. It also needs the Clerk values and `make setup`, as in the README's [Run the dev server](../README.md#run-the-dev-server). `make prod-sim-up` starts it without following the logs, and `make prod-sim-down` stops it.

- Dev and prod-sim run one at a time: starting either replaces the other's app. They also share the local Postgres and Infisical, and dev clears the app's data from both every time it starts, so starting dev deletes every tenant, tenant schema and Infisical folder that prod-sim created.
- `make test` and starting over also remove prod-sim, along with the infra it runs on.
- Variables set in your shell override the env files, as usual for Compose. Don't set the app's variables globally.
