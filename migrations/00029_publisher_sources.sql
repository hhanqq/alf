-- +goose Up
ALTER TABLE sources DROP CONSTRAINT sources_kind_check,
    ADD CONSTRAINT sources_kind_check CHECK (kind IN ('rss','demo','web','html','govuk')),
    ADD COLUMN html_card jsonb,
    ADD COLUMN headline_only boolean NOT NULL DEFAULT false,
    ADD CONSTRAINT html_source_has_card CHECK ((kind = 'html') = (html_card IS NOT NULL));

-- +goose Down
-- Preserve collected articles and their publisher on downgrade.
ALTER TABLE sources DROP CONSTRAINT html_source_has_card, DROP CONSTRAINT sources_kind_check;
UPDATE sources SET enabled=false WHERE headline_only;
UPDATE sources SET kind='web', enabled=false WHERE kind IN ('html','govuk');
ALTER TABLE sources DROP COLUMN html_card, DROP COLUMN headline_only,
    ADD CONSTRAINT sources_kind_check CHECK (kind IN ('rss','demo','web'));
