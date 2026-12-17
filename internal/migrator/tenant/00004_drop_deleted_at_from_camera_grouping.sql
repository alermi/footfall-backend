-- +goose Up
-- Nothing ever set this column: groupings couldn't be deleted before, and now it's a hard delete.
ALTER TABLE ONLY camera_grouping DROP COLUMN deleted_at;

-- +goose Down
-- Forward only
