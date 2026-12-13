-- +goose Up
ALTER TABLE ONLY tenant ALTER COLUMN initial_invitation_id DROP NOT NULL;
ALTER TABLE ONLY tenant ALTER COLUMN initial_invitation_id DROP DEFAULT;

UPDATE tenant SET initial_invitation_id = NULL WHERE initial_invitation_id = '';

-- +goose Down
-- Forward only
