-- +goose Up
-- 00002 copied the links in this column to camera_camera_grouping.
ALTER TABLE ONLY camera DROP COLUMN camera_grouping_id;

-- +goose Down
-- Forward only
