-- +goose Up
CREATE TABLE background_work (
    singleton boolean PRIMARY KEY DEFAULT true CHECK (singleton),
    enabled boolean NOT NULL DEFAULT false,
    revision bigint NOT NULL DEFAULT 0
);
INSERT INTO background_work DEFAULT VALUES;

-- +goose Down
DROP TABLE background_work;
