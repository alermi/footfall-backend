# Spec Delta

## Purpose

Describes the cameras a tenant keeps in the app: the types there are, the fields each type has, how clients add, list, change and remove cameras, and which cameras the API fetches counts from.

## ADDED Requirements

### Requirement: Every camera has a type

Every camera SHALL have a `type`, either `raysharp` or `dahua`. Clients SHALL give the type when they add a camera, and it SHALL NOT change afterwards. Cameras that were added before types existed SHALL have the type `raysharp`.

#### Scenario: Camera from before types existed

- **GIVEN** a camera that was added before cameras had a type
- **WHEN** a client lists the tenant's cameras
- **THEN** the camera has the type `raysharp`
- **AND** its other fields are the same as before

#### Scenario: Adding a RaySharp camera

- **WHEN** a client sends `POST /cameras` with the type `raysharp` and a RaySharp camera's fields, username and password
- **THEN** the API answers 201 with the new camera, whose type is `raysharp`

#### Scenario: Missing or unknown type

- **WHEN** a client sends `POST /cameras` without a `type`, or with one that is neither `raysharp` nor `dahua`
- **THEN** the API answers 400 with the code `bad_request`
- **AND** no camera is added

### Requirement: Cameras are returned with the fields of their type

Wherever the API returns a camera, it SHALL return one flat object with the camera's `id`, its `type` and the fields of that type. For `raysharp` these are `p2p_id`, `port`, `ddns_id_server_addr`, `p2p_type`, `oem_type` and `protocol`. For `dahua` this is `serial_number`. The fields of the other type SHALL be left out.

#### Scenario: Listing cameras of both types

- **GIVEN** a tenant with a RaySharp camera and a Dahua camera
- **WHEN** a client sends `GET /cameras`
- **THEN** the RaySharp camera has its six fields and no `serial_number`
- **AND** the Dahua camera has its `serial_number` and none of the six RaySharp fields
- **AND** both have `id`, `type` and `camera_groupings`

#### Scenario: Listing groupings with cameras of both types

- **GIVEN** a grouping with a RaySharp camera and a Dahua camera
- **WHEN** a client sends `GET /camera-groupings`
- **THEN** each camera in the grouping has its `id`, its `type` and the fields of that type, but no `camera_groupings`

### Requirement: Adding a Dahua camera

`POST /cameras` with the type `dahua` SHALL add a camera with the given `serial_number`, which is required, and put it in the groupings in `camera_grouping_ids`, which is optional. A Dahua camera has no username or password. The API SHALL ignore a RaySharp camera's fields in such a request, as it ignores any field it doesn't know.

#### Scenario: Dahua camera added

- **WHEN** a client sends `POST /cameras` with the type `dahua`, a `serial_number` and a grouping in `camera_grouping_ids`
- **THEN** the API answers 201 with the new camera
- **AND** the camera has that serial number and is in that grouping

#### Scenario: Missing serial number

- **WHEN** a client sends `POST /cameras` with the type `dahua` and a missing or empty `serial_number`
- **THEN** the API answers 400 with the code `bad_request`
- **AND** no camera is added

#### Scenario: RaySharp fields sent for a Dahua camera

- **WHEN** a client adds a Dahua camera and also sends `p2p_id`, `username` and `password`
- **THEN** the API answers 201
- **AND** the new camera has none of the RaySharp fields

### Requirement: Serial numbers are unique among current cameras

No two of a tenant's current cameras SHALL have the same `serial_number`. A removed camera SHALL NOT count, so its serial number can be used again. Doing that SHALL add a new camera, with a new `id` and without the removed camera's groupings and counts.

#### Scenario: Serial number is taken

- **GIVEN** a Dahua camera
- **WHEN** a client adds another camera with the same serial number to the same tenant
- **THEN** the API answers 409 with the code `camera_already_exists`
- **AND** no camera is added

#### Scenario: Serial number of a removed camera

- **GIVEN** a Dahua camera that was in a grouping and has been removed
- **WHEN** a client adds a camera with the same serial number and no groupings
- **THEN** the API answers 201 with a camera that has a different `id` and no groupings
- **AND** the tenant's cameras include only the new one of the two

### Requirement: Changing a Dahua camera

`PATCH /cameras/{camera_id}` SHALL change a Dahua camera's groupings, and nothing else. When the request has `record` or `credentials`, which only RaySharp cameras have, the API SHALL answer 400 with the code `bad_request` and change nothing. A serial number SHALL NOT change: a wrong one is corrected by removing the camera and adding it again.

#### Scenario: Changing the groupings

- **WHEN** a client sends `PATCH /cameras/{camera_id}` for a Dahua camera with `camera_grouping_ids`
- **THEN** the API answers 200
- **AND** the camera is in exactly those groupings

#### Scenario: Sending RaySharp settings or credentials

- **WHEN** a client sends `PATCH /cameras/{camera_id}` for a Dahua camera with `record` or `credentials`, together with `camera_grouping_ids`
- **THEN** the API answers 400 with the code `bad_request`
- **AND** the camera stays in the groupings it was in

#### Scenario: Sending a serial number

- **WHEN** a client sends `PATCH /cameras/{camera_id}` for a Dahua camera with only a `serial_number`
- **THEN** the API answers 400 with the code `bad_request`
- **AND** the camera keeps its serial number

### Requirement: Required settings can't be emptied

When the `record` of a `PATCH /cameras/{camera_id}` has an empty `p2p_type`, `oem_type` or `protocol`, the API SHALL answer 400 with the code `bad_request` and change nothing.

#### Scenario: Emptying a required setting

- **WHEN** a client sends `PATCH /cameras/{camera_id}` for a RaySharp camera with a new `port` and an empty `protocol` in `record`
- **THEN** the API answers 400 with the code `bad_request`
- **AND** the camera keeps its port and its protocol

### Requirement: Removing a Dahua camera

`DELETE /cameras/{camera_id}` SHALL remove a Dahua camera from the lists of cameras, groupings and statuses.

#### Scenario: Dahua camera removed

- **GIVEN** a Dahua camera in a grouping
- **WHEN** a client sends `DELETE /cameras/{camera_id}` for it
- **THEN** the API answers 200
- **AND** the camera is no longer in `GET /cameras`, `GET /camera-groupings` or `GET /cameras/status`

### Requirement: Counts are fetched only from RaySharp cameras

The API SHALL fetch counts only from RaySharp cameras. The scheduled fetch SHALL skip Dahua cameras, and having one SHALL NOT affect the fetches of the tenant's RaySharp cameras. The API SHALL answer `POST /cameras/{camera_id}/activity-backfills` for a Dahua camera with 400 and the code `bad_request`.

#### Scenario: Scheduled fetch for a tenant with both types

- **GIVEN** a tenant with a RaySharp camera and a Dahua camera
- **WHEN** the scheduled fetch runs
- **THEN** it fetches the RaySharp camera's missing counts
- **AND** it doesn't try to connect to the Dahua camera

#### Scenario: Backfill for a Dahua camera

- **WHEN** a client sends `POST /cameras/{camera_id}/activity-backfills` for a Dahua camera
- **THEN** the API answers 400 with the code `bad_request`

### Requirement: Dahua cameras have a status

`GET /cameras/status` SHALL list Dahua cameras too. Nothing updates their state, so it SHALL be `unknown` once the camera is added or the API has started, and `idle` after 20 minutes.

#### Scenario: Status of a new Dahua camera

- **WHEN** a client sends `GET /cameras/status` right after adding a Dahua camera
- **THEN** the camera is listed with the state `unknown`
