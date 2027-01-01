# Tasks

The decisions named here are in [design.md](design.md), and the quoted requirements in [the spec](specs/camera-management/spec.md).

## 1. Table and model

- [x] 1.1 Rename `CameraConnectionConfig` to `RaySharpDetails`, and the fields, parameters and variables named after it to `Details` or `details` (decision 2). Nothing calls the method `CameraConnectionConfig()`, so delete it. Verify: `make check` passes, and no name in the Go code contains `ConnectionConfig`.
- [x] 1.2 Create the migration `internal/migrator/tenant/00005_add_dahua_cameras.sql` with `goose -s create add_dahua_cameras sql`: the columns `type` and `serial_number`, the six RaySharp columns made nullable, the first three checks and the unique index (decision 1). Verify: after migrating a schema that already has a camera in it, that camera is a `raysharp` one and its other fields are unchanged.
- [x] 1.3 Give `models.Camera` the fields `Type`, `RaySharp` and `Dahua`, with a new `DahuaDetails` struct for the serial number, GORM tags for the checks and the index, and `MarshalJSON` (decisions 2 and 5). Update the code, test fixtures and tests that read RaySharp fields from a camera, which the compiler lists. Add `type` to the camera responses in `api/openapi.yaml`. Verify: `TestSchemaDrift` and the existing service and route tests pass.
- [x] 1.4 Refuse empty required fields: add a condition for each to the checks in the migration and the model, and remove `Camera.BeforeCreate` (decision 1). Make `modifyCameraHandler` answer 400 for an empty `p2p_type`, `oem_type` or `protocol`, and give the three a `minLength` in `api/openapi.yaml`. Fill in the required fields that test cameras lack. Verify: a new route test covers the scenario of "Required settings can't be emptied", the existing tests pass, and an OpenAPI 3.1 linter accepts the file.

## 2. Adding, listing and removing Dahua cameras

- [ ] 2.1 Rename `CreateCamera` to `CreateRaySharpCamera`, add `CreateDahuaCamera`, and move the insert they share into a private method (decision 4). Change the comment and the error in `InsertCamera`, which only know the P2P ID. Update the dev seed in `internal/devutils/devutils.go` and the tests that create cameras. Verify: the existing service tests pass.
- [ ] 2.2 Make `addCameraHandler` switch on `type` (decisions 4, 6 and 7), and make `RemoveCamera` delete a stored login only for RaySharp cameras (decision 3). Add `type` to the requests in the existing route tests. Verify: new route tests cover the scenarios of "Every camera has a type", "Adding a Dahua camera", "Serial numbers are unique among current cameras" and "Removing a Dahua camera", except the one about cameras from before types existed, which 1.2 checks.
- [ ] 2.3 Add route tests for `GET /cameras`, `GET /camera-groupings` and `GET /cameras/status` with cameras of both types. Verify: they cover the scenarios of "Cameras are returned with the fields of their type" and "Dahua cameras have a status".
- [ ] 2.4 Update `api/openapi.yaml`: `CameraFields` becomes a `oneOf` of `RaySharpCameraFields` and `DahuaCameraFields`, and `CreateCameraRequest` one of `CreateRaySharpCameraRequest` and `CreateDahuaCameraRequest`. A required `type` tells them apart. Add a Dahua example, and name `serial_number` in the 409 of `POST /cameras`. Verify: an OpenAPI 3.1 linter accepts the file, and its examples have the same fields as the responses in the route tests.

## 3. Changing cameras and fetching counts

- [ ] 3.1 Make `ModifyCamera` return a new `ErrUnsupportedByCameraType` for `record` or `credentials` on a Dahua camera, before it writes anything, and turn it into a 400 in `modifyCameraHandler` (decision 3). Verify: new route tests cover the scenarios of "Changing a Dahua camera".
- [ ] 3.2 Make `BuildUniformActivityFetchParams` skip cameras without RaySharp fields, and make the backfill handler answer 400 for a Dahua camera (decision 3). Verify: a service test runs `FetchAllMissingCCData` for a tenant with both types and for one with only a Dahua camera, and a route test covers the backfill.
- [ ] 3.3 Say in `api/openapi.yaml` that `record`, `credentials` and `POST /cameras/{camera_id}/activity-backfills` are only for `raysharp` cameras. Verify: an OpenAPI 3.1 linter accepts the file.
- [ ] 3.4 Correct the documentation that knows only RaySharp cameras: in `README.md` the diagram's "IP cameras", the paragraph about the scheduler and the one that calls RaySharp the camera vendor, and in `docs/development.md` the start of "Camera SDK". Add a rule to `AGENTS.md`: `camera.RaySharp` and `camera.Dahua` are nil unless the camera is of that type, so check them first, because the compiler doesn't, and a panic in the scheduler stops the API. Verify: none of the three files says that every camera is a RaySharp one, or that the API fetches from every camera.

## 4. The whole change

- [ ] 4.1 Run `make check` and the full test suite, and verify that both pass. `make test` removes a dev stack running in the same folder, so while one is up, run the tests in a Compose project of their own.

## Workflow follow-up

- Before this change is released, the website has to send `type: "raysharp"` when it adds a camera (see "Migration Plan" in design.md).
- Also before the release, check that no camera in production has an empty required field (see "Risks / Trade-offs" in design.md).
