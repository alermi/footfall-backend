-- +goose Up
CREATE TABLE camera_camera_grouping (
    camera_id bigint NOT NULL,
    camera_grouping_id bigint NOT NULL
);

ALTER TABLE ONLY camera_camera_grouping
    ADD CONSTRAINT camera_camera_grouping_pkey PRIMARY KEY (camera_id, camera_grouping_id);

ALTER TABLE ONLY camera_camera_grouping
    ADD CONSTRAINT fk_camera_camera_grouping_camera FOREIGN KEY (camera_id) REFERENCES camera(id);

ALTER TABLE ONLY camera_camera_grouping
    ADD CONSTRAINT fk_camera_camera_grouping_camera_grouping FOREIGN KEY (camera_grouping_id) REFERENCES camera_grouping(id);

INSERT INTO camera_camera_grouping (camera_id, camera_grouping_id)
SELECT id, camera_grouping_id FROM camera;

ALTER TABLE ONLY camera DROP CONSTRAINT fk_camera_grouping_cameras;
ALTER TABLE ONLY camera ALTER COLUMN camera_grouping_id DROP NOT NULL;

-- +goose Down
-- Forward only