-- +goose Up
ALTER TABLE news ADD COLUMN publisher_url text;

-- +goose Down
ALTER TABLE news DROP COLUMN publisher_url;
