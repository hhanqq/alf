-- +goose Up
ALTER TABLE background_work ALTER COLUMN enabled SET DEFAULT true;
UPDATE background_work SET enabled = true, revision = revision + 1
WHERE singleton AND NOT enabled;

-- +goose Down
ALTER TABLE background_work ALTER COLUMN enabled SET DEFAULT false;
