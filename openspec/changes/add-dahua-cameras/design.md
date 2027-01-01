# Design

## Context

[proposal.md](proposal.md) has the reasons and the scope, and [the spec](specs/camera-management/spec.md) has the behavior. What shapes the approach:

- A camera is one row in its tenant's `camera` table. The six RaySharp fields are `NOT NULL` columns, and `models.Camera` embeds them as `CameraConnectionConfig`, so the code reads `camera.P2PID` directly.
- A RaySharp camera's username and password are in Infisical, stored under its P2P ID.
- The scheduler builds one fetch request for all of a tenant's cameras. If it can't get the login of one of them, the whole request fails. A panic there would stop the API, because only the HTTP handlers recover from panics.
- Migrations are normally additive, because a rollback runs the previous release on the new schema. This release won't be rolled back, so its migration doesn't have to be.
- `camera_proxy_worker` gets `CameraConnectionConfig` as JSON, so the JSON names of its fields have to stay.

## Goals / Non-Goals

**Goals:**

- Only a few places in the code have to know a camera's type.

**Non-Goals:**

- A structure that fits any number of camera types.
- Checking the format of a serial number. It's stored as the client sends it, like a P2P ID.

## Decisions

### 1. One table, with a check for each type

`camera` gets the columns `type` and `serial_number`, and its six RaySharp columns become nullable. The first three checks and the index replace what `NOT NULL` ensured, so every row has the fields of its own type and no others. The checks also refuse empty required fields:

```sql
CHECK (type IN ('raysharp', 'dahua'))
CHECK (p2p_id <> '' AND num_nonnulls(p2p_id, port, ddns_id_server_addr, p2p_type, oem_type, protocol) = CASE WHEN type = 'raysharp' THEN 6 ELSE 0 END)
CHECK (serial_number <> '' AND (serial_number IS NOT NULL) = (type = 'dahua'))
CHECK (port > 0)
CHECK (p2p_type <> '')
CHECK (oem_type <> '')
CHECK (protocol <> '')
UNIQUE INDEX ON camera (serial_number) WHERE deleted_at IS NULL
```

- `type` is `NOT NULL` without a default, so an insert that leaves it out fails. The migration fills the existing rows with `raysharp`.
- Go code that forgets a field writes an empty string or a 0, not NULL, so every required field has a condition of its own against that. The other type's fields are NULL, which passes. `ddns_id_server_addr` has no such condition, because it may be empty.
- These conditions replace `Camera.BeforeCreate`, which covers only the P2P ID, and only when a camera is added. Clients get a 400 from the handlers, before the table has to refuse anything.
- The unique index skips removed cameras, the way the one on `p2p_id` does.
- The GORM tags describe the same checks and index, because `TestSchemaDrift` compares the models with the migrations. GORM allows only one check per field, so the conditions for `p2p_id` and `serial_number` are part of their type's check.

Alternative: a table for each type next to a shared one. Every read would need a join.

### 2. Each type's fields sit behind their own pointer

`models.Camera` gets `Type` and two pointers, `RaySharp *RaySharpDetails` and `Dahua *DahuaDetails`. `RaySharpDetails` is today's embedded `CameraConnectionConfig` under a new name, because the old one sounds as if every camera had it. `DahuaDetails` is new and holds the serial number, the only Dahua field so far. They're called details, not settings, because a P2P ID and a serial number identify a camera and can't be changed.

Only the pointer of the camera's own type is set. GORM stores the nil one as NULLs and reads NULLs back as nil. `camera.P2PID` no longer compiles, so the compiler lists every place that assumes RaySharp. Code that needs a type's fields checks its pointer for nil first. Neither the compiler nor `go vet` notices when that check is missing, so the tests run a Dahua camera through every place that needs one (decision 3).

Alternatives:

- Keep the embedded struct. The existing code would still compile, and would read empty RaySharp fields from a Dahua camera.
- Put `SerialNumber` directly on `Camera`, because Dahua has no other field yet. The two types would then be modeled differently, and the serial number would have to move once Dahua gets more fields.
- A separate `RaySharpCamera` type for the code that fetches counts. It would make a missing nil check impossible there, but only `BuildUniformActivityFetchParams` needs one. The code after it gets the `RaySharpDetails` themselves.

### 3. Four places depend on the type

- `BuildUniformActivityFetchParams` skips cameras without RaySharp fields. It does this itself instead of relying on its callers, so no caller can stop a tenant's fetches.
- The backfill handler answers 400 before it builds a request. Without that check the request would be empty, and the answer a 500.
- `ModifyCamera` refuses `record` and `credentials` for a Dahua camera before it writes anything. It returns a new `service.ErrUnsupportedByCameraType`, which the handler turns into a 400.
- `RemoveCamera` deletes the stored login only for RaySharp cameras.

### 4. One service method per type for adding cameras

`CreateCamera` becomes `CreateRaySharpCamera`, and `CreateDahuaCamera(ctx, details, groupingIDs)` joins it. Both use one private method that inserts the camera, sets its groupings and reads it back in one transaction. `CreateDahuaCamera` writes only to Postgres, so it needs no rollback steps.

`addCameraHandler` decodes one request and switches on `type`. Each case checks its type's required fields and calls its method.

Alternative: one method with a general input and optional credentials. It would accept combinations that make no sense, like a RaySharp camera without a login, and would have to check for them.

### 5. `Camera.MarshalJSON` makes the JSON flat

```go
func (c Camera) MarshalJSON() ([]byte, error) {
	// alias has the same fields but no methods, so json.Marshal doesn't call this method again.
	type alias Camera
	return json.Marshal(struct {
		alias
		*RaySharpDetails // a nil one is left out
		*DahuaDetails
	}{alias(c), c.RaySharp, c.Dahua})
}
```

The fields `RaySharp` and `Dahua` have the tag `json:"-"`. This covers every response with a camera in it, including the cameras inside groupings.

Alternatives:

- One JSON object per type, such as `"raysharp": {...}`. It needs no method, but it changes the JSON of every RaySharp camera, which breaks the current website.
- Response structs in `httpserver`. They give the same JSON, but need code that copies cameras, and groupings with their cameras, into them.

### 6. `POST` ignores the other type's fields, `PATCH` refuses them

A `POST` names the type, so extra fields are ignored like any unknown field. A `PATCH` doesn't name it, and ignoring `record` or `credentials` would answer 200 to a change that never happened. `serial_number` isn't a field of `PATCH`, just as `p2p_id` isn't one today.

### 7. `type` is required, and there are no new error codes

With a default of `raysharp`, a client that forgets the `type` of a Dahua camera would get an error about a missing `p2p_id`. The existing codes `bad_request` and `camera_already_exists` are enough: a client knows a camera's type from the list, so it doesn't need a code of its own for the wrong type.

## Risks / Trade-offs

- [Once `type` is required, a website that doesn't send it can't add cameras] → The website sends `type` first. Today's API ignores the field.
- [The website can't show a camera list that has a Dahua camera in it] → Nobody adds a Dahua camera until the website supports them. The API doesn't enforce this.
- [The previous release doesn't fully work on the new schema: it can't add cameras, because it doesn't set `type`, and a Dahua camera stops its fetches for that whole tenant] → Accepted, because this release won't be rolled back.
- [A camera that already has an empty required field makes the migration fail, and then the API doesn't start. Until now, `PATCH` could empty `p2p_type`, `oem_type` and `protocol`] → Before the release, look for such cameras in production, removed ones included.
- [A Dahua camera shows as `idle` 20 minutes after it was added, or after the API started] → Accepted until reports can be taken in. That change sets a status rule that fits hourly reports.
- [Two tenants can have a camera with the same serial number] → Accepted, as with P2P IDs. If the report intake is going to find a report's tenant by serial number, that change has to rule it out.
- [A field that both structs have, such as `port`, gets lost without an error: the JSON leaves it out for both types, and if both map to the same column, GORM stores a Dahua camera's value as NULL] → This matters once Dahua cameras get a field that RaySharp has too. It then needs a column of its own, and `MarshalJSON` has to embed only the struct of the camera's type.

## Migration Plan

1. Website: send `type: "raysharp"` when adding a camera, and release that.
2. Backend: check that no camera in production has an empty required field, then release this change. `db-migrate` updates the tenant schemas before the API starts.
3. Website: support Dahua cameras. After that, the first one can be added.

Rollback: none. See the risk about the previous release.
