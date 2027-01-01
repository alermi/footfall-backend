# Proposal

## Why

The app can only store RaySharp cameras: every camera needs the six fields the RaySharp SDK connects with. Dahua cameras have none of them. They have a serial number, and they will report their counts to the API themselves, so they have to be stored before those reports can be taken in.

## What Changes

- Every camera has a `type`, `raysharp` or `dahua`. Existing cameras become `raysharp`.
- A Dahua camera has a `serial_number` and none of the RaySharp fields: `p2p_id`, `port`, `ddns_id_server_addr`, `p2p_type`, `oem_type` and `protocol`. It has no username or password yet.
- `serial_number` follows the rules of `p2p_id`: it is unique among the tenant's current cameras, can't be changed, and can be used again once its camera is removed.
- **BREAKING**: `POST /cameras` requires `type`.
- Responses list a camera's `type` next to that type's fields, in one flat object. RaySharp cameras keep every field they have today.
- `PATCH /cameras/{camera_id}` can change only the groupings of a Dahua camera. It refuses `record` and `credentials` with a 400.
- `PATCH /cameras/{camera_id}` refuses an empty `p2p_type`, `oem_type` or `protocol` with a 400. Today it stores them.
- `POST /cameras/{camera_id}/activity-backfills` refuses Dahua cameras with a 400.
- The scheduler polls only RaySharp cameras. Without this, a single Dahua camera would stop polling for its whole tenant.

Left for later changes:

- Taking in the reports of Dahua cameras, including the login they send and a status rule that fits hourly reports
- Pulling counts from Dahua cameras
- Dahua support on the website, which is in another repository

## Capabilities

### New Capabilities

- `camera-management`: the types of camera a tenant can have, the fields of each type, how cameras are added, listed, changed and removed, and which of them the API fetches counts from.

### Modified Capabilities

None. The project has no specs yet.

## Impact

- **Database:** one migration of the `camera` table in every tenant schema.
- **Code:** `internal/models`, `internal/storage`, `internal/service` and `internal/httpserver`, plus the dev seed and the test fixtures, which build RaySharp cameras. A rename also touches the code that fetches from RaySharp cameras: `internal/cameraclient`, `internal/cameraproxy` and `cmd`.
- **API:** `api/openapi.yaml` describes both types.
- **Docs:** `README.md` and `docs/development.md` name RaySharp as the only camera vendor.
- **Website:** before this change is released, it has to send `type` when it adds a camera. Before the first Dahua camera is added, it has to support them, because it can't read a camera without a `p2p_id`.
- **Dependencies:** none.
