-- +goose Up
ALTER TABLE conversations ADD COLUMN general boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT conversations_general_context CHECK (NOT general OR (story_id IS NULL AND insight_id IS NULL));

-- +goose Down
ALTER TABLE conversations DROP COLUMN general;
