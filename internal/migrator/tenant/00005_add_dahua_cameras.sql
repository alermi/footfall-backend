-- +goose Up
-- The default is only there for the existing cameras. New ones have to name their type.
ALTER TABLE ONLY camera ADD COLUMN type text DEFAULT 'raysharp' NOT NULL;
ALTER TABLE ONLY camera ALTER COLUMN type DROP DEFAULT;
ALTER TABLE ONLY camera ADD COLUMN serial_number text;

ALTER TABLE ONLY camera ALTER COLUMN p2p_id DROP NOT NULL;
ALTER TABLE ONLY camera ALTER COLUMN port DROP NOT NULL;
ALTER TABLE ONLY camera ALTER COLUMN ddns_id_server_addr DROP NOT NULL;
ALTER TABLE ONLY camera ALTER COLUMN p2p_type DROP NOT NULL;
ALTER TABLE ONLY camera ALTER COLUMN oem_type DROP NOT NULL;
ALTER TABLE ONLY camera ALTER COLUMN protocol DROP NOT NULL;

-- In place of NOT NULL: every camera has all the fields of its own type and none of the other's.
ALTER TABLE ONLY camera
    ADD CONSTRAINT chk_camera_type CHECK (type IN ('raysharp', 'dahua'));

ALTER TABLE ONLY camera
    ADD CONSTRAINT chk_camera_raysharp CHECK (p2p_id <> '' AND num_nonnulls(p2p_id, port, ddns_id_server_addr, p2p_type, oem_type, protocol) = CASE WHEN type = 'raysharp' THEN 6 ELSE 0 END);

ALTER TABLE ONLY camera
    ADD CONSTRAINT chk_camera_dahua CHECK (serial_number <> '' AND (serial_number IS NOT NULL) = (type = 'dahua'));

-- Go code that forgets a field writes '' or 0, not NULL, so every required field refuses those too.
-- For p2p_id and serial_number the checks above do it, because GORM allows only one check per field.
-- The other type's fields are NULL, which passes, and ddns_id_server_addr may be empty.
ALTER TABLE ONLY camera ADD CONSTRAINT chk_camera_port CHECK (port > 0);
ALTER TABLE ONLY camera ADD CONSTRAINT chk_camera_p2p_type CHECK (p2p_type <> '');
ALTER TABLE ONLY camera ADD CONSTRAINT chk_camera_oem_type CHECK (oem_type <> '');
ALTER TABLE ONLY camera ADD CONSTRAINT chk_camera_protocol CHECK (protocol <> '');

-- Like the index on p2p_id, it skips removed cameras, so their serial numbers can be used again.
CREATE UNIQUE INDEX idx_camera_serial_number_active ON camera USING btree (serial_number) WHERE (deleted_at IS NULL);

-- +goose Down
-- Forward only
