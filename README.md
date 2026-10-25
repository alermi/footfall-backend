# go-listen

## Where each file runs

Only `compose-prod.yaml` runs in production: Coolify deploys it to a Linux VPS. The other compose files are local tooling for Windows with Docker Desktop. The exceptions are the test stack and `compose-setup.yaml`, which CI also runs on Linux.

| File | Purpose | Runs on | Started by |
|---|---|---|---|
| `compose-prod.yaml` | The app (`alte-listen`) and its migration gate (`db-migrate`). Coolify supplies every variable it lists. | Linux VPS, via Coolify. Also locally, for prod-sim. | Coolify, `make prod-sim` |
| `compose-infra.yaml` | Local Postgres, Infisical, Redis and Infisical's Postgres. Data is kept in `postgres-data/` and `postgres-infisical-data/`. | Windows, Docker Desktop | `make dev`, `make prod-sim` |
| `compose-dev.yaml` | The app with hot reload (air). Includes `compose-infra.yaml`. | Windows, Docker Desktop | `make dev` |
| `compose-it.yaml` | Integration tests against throwaway Postgres and Infisical. | Windows, Docker Desktop. Also CI on Ubuntu (GitHub Actions). | `make test` and the other `test*` targets |
| `compose-setup.yaml` | Writes `.env.generated.infisical-server`, the test Infisical's keys and admin login, if it's missing. | Windows, Docker Desktop. Also CI on Ubuntu (GitHub Actions). | The `test*` targets |
| `compose.debug.yaml` | Delve overlay for `compose-it.yaml`. | Windows, Docker Desktop | `make debug-test` |
| `prod-sim.env` | Local addresses for the variables `compose-prod.yaml` requires, reached through `host.docker.internal`. | Windows, Docker Desktop | `make prod-sim` |

The `Makefile` runs on Windows (GNU Make, from PowerShell or Git Bash) and in CI on Linux, so its recipes can't rely on POSIX-only tools.

The passwords in the local files are throwaway credentials for containers that only exist on a developer machine or a CI runner. Real secrets live in `.env`, which is untracked, and in Coolify for production. `.env.example` lists every variable `.env` needs and where each value comes from. The test Infisical's keys and admin login are generated instead, into `.env.generated.infisical-server`. It's untracked and never edited by hand; delete it to get new values.

## Camera SDK

The RaySharp camera SDK is proprietary, so its libraries and headers aren't in this repo. The Dockerfile's `rssdk` stage copies them from the private image `ghcr.io/alermi/rssdk`.

- With access to that image, run `docker login ghcr.io` once with a classic token that has `read:packages`. Every target then builds as usual.
- Without access, bring your own copy of the SDK and replace the stage with it:

  ```sh
  docker build --build-context rssdk=path/to/sdk --target runtime .
  ```

  The folder needs the same layout as the image:

  ```
  RSMedia.h
  RSParameter.h
  RSSDKWrapper.h
  bin/    the SDK's .so files, libjson-c.so.5.1.0, and OpenSSL 1.1's libssl.so.1.1 and libcrypto.so.1.1
  ```

  The SDK needs OpenSSL 1.1, which Debian bookworm no longer ships. The `make` targets don't pass `--build-context`, so they always use the image. The exception is `make .env.generated.infisical-server`, whose `setup` stage doesn't need the SDK.
- To publish a new SDK version, put its files in `external/rssdkadapter/` (Git ignores them there, and so do builds from the repo root), build the image with `docker build -f external/rssdkadapter/sdk.Dockerfile -t ghcr.io/alermi/rssdk:<next> external/rssdkadapter`, push it, and update the tag in the Dockerfile.

## Production rehearsal

`make prod-sim` starts `compose-infra.yaml`, then runs `compose-prod.yaml` unchanged as its own project, `go-listen-prod-sim`, with values from `.env` and `prod-sim.env`. The app reaches the infra through its published ports via `host.docker.internal`, which Docker Desktop provides. `make prod-sim-down` stops both.

- Dev and prod-sim both publish port 3001, so run one at a time. Stop dev with `make dev-down`.
- Variables set in your shell override `.env` and `prod-sim.env`, as usual for Compose. Don't set the app's variables globally.
