-- +goose Up
ALTER TABLE news DROP CONSTRAINT news_content_scope_check;
-- Legacy 'full' did not check that an actual article container was found.
UPDATE news SET content_scope=CASE WHEN content_scope='full' THEN 'partial' ELSE coalesce(content_scope,'unknown') END;
ALTER TABLE news ALTER COLUMN content_scope SET DEFAULT 'unknown';
ALTER TABLE news ALTER COLUMN content_scope SET NOT NULL;
ALTER TABLE news ADD CONSTRAINT news_content_scope_check CHECK(content_scope IN ('full','partial','snippet','unknown'));
ALTER TABLE news
 ADD COLUMN content_origin TEXT NOT NULL DEFAULT '',
 ADD COLUMN content_status TEXT NOT NULL DEFAULT 'not_requested',
 ADD COLUMN content_reason TEXT NOT NULL DEFAULT '',
 ADD COLUMN content_url TEXT NOT NULL DEFAULT '',
 ADD COLUMN content_fetched_at TIMESTAMPTZ,
 ADD COLUMN content_retry_after TIMESTAMPTZ,
 ADD COLUMN content_truncated BOOLEAN NOT NULL DEFAULT false;
ALTER TABLE insights ADD COLUMN news_content_hash TEXT NOT NULL DEFAULT '';
ALTER TABLE agent_runs ADD COLUMN news_content_hash TEXT NOT NULL DEFAULT '';

-- +goose Down
ALTER TABLE insights DROP COLUMN news_content_hash;
ALTER TABLE agent_runs DROP COLUMN news_content_hash;
ALTER TABLE news DROP COLUMN content_origin,
 DROP COLUMN content_status, DROP COLUMN content_reason, DROP COLUMN content_url,
 DROP COLUMN content_fetched_at, DROP COLUMN content_retry_after, DROP COLUMN content_truncated;

ALTER TABLE news DROP CONSTRAINT news_content_scope_check;
UPDATE news SET content_scope='snippet' WHERE content_scope IN ('partial','unknown');
ALTER TABLE news ALTER COLUMN content_scope DROP DEFAULT;
ALTER TABLE news ALTER COLUMN content_scope DROP NOT NULL;
ALTER TABLE news ADD CONSTRAINT news_content_scope_check CHECK(content_scope IN ('full','snippet'));
