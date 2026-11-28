-- +goose Up
CREATE TABLE competitor_subscriptions (
    user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    name text NOT NULL CHECK (length(name) BETWEEN 2 AND 100),
    name_key text GENERATED ALWAYS AS (lower(name)) STORED,
    since timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (user_id, name_key)
);

CREATE TABLE key_news_subscriptions (
    user_id bigint PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    since timestamptz NOT NULL DEFAULT now()
);

CREATE TABLE telegram_accounts (
    user_id bigint PRIMARY KEY REFERENCES users ON DELETE CASCADE,
    chat_id bigint UNIQUE,
    linked_at timestamptz,
    available_at timestamptz NOT NULL DEFAULT now(),
    link_hash bytea UNIQUE,
    link_expires timestamptz
);

CREATE TABLE telegram_deliveries (
    user_id bigint NOT NULL REFERENCES users ON DELETE CASCADE,
    news_id bigint NOT NULL REFERENCES news ON DELETE CASCADE,
    retry_at timestamptz, -- NULL after successful delivery
    PRIMARY KEY (user_id, news_id)
);

CREATE INDEX news_subscription_time ON news(fetched_at);
CREATE INDEX news_subscription_text ON news USING gin
    (to_tsvector('russian', title || ' ' || coalesce(summary,'') || ' ' || coalesce(body,'')))
    WHERE source_id NOT IN ('manual','web','demo');

CREATE VIEW subscription_news AS
SELECT n.* FROM news n JOIN sources src ON src.id=n.source_id
WHERE src.kind IN ('rss','html','govuk')
  AND n.source_id NOT IN ('manual','web','demo') AND lower(n.url) NOT LIKE 'demo:%';

-- Match production.ModelAllowed when using stored classifier output.
CREATE VIEW subscription_enrichment AS
SELECT e.* FROM news_enrichment e
WHERE trim(coalesce(e.model,'')) <> ''
  AND e.model !~* 'stub|mock|demo|fallback|prefilter|(^|[/:_-])rules([/:_-]|$)';

CREATE VIEW subscription_matches AS
SELECT s.user_id, n.id AS news_id
FROM competitor_subscriptions s JOIN subscription_news n ON n.fetched_at >= s.since
WHERE to_tsvector('russian', n.title || ' ' || coalesce(n.summary,'') || ' ' || coalesce(n.body,''))
      @@ (phraseto_tsquery('russian',s.name) || phraseto_tsquery('simple',s.name))
UNION
SELECT s.user_id,n.id FROM competitor_subscriptions s
JOIN subscription_news n ON n.fetched_at >= s.since
JOIN subscription_enrichment e ON e.news_id=n.id
WHERE EXISTS (SELECT 1 FROM jsonb_array_elements(e.entities) entity
              WHERE entity->>'type'='company' AND lower(entity->>'name')=s.name_key)
UNION
SELECT k.user_id,n.id FROM key_news_subscriptions k
JOIN subscription_news n ON n.fetched_at >= k.since
JOIN subscription_enrichment e ON e.news_id=n.id
-- classifier.py defines 0.8–1 as nationwide business events.
WHERE e.relevant AND e.importance >= 0.8;

-- +goose Down
DROP VIEW subscription_matches, subscription_enrichment, subscription_news;
DROP INDEX news_subscription_text;
DROP INDEX news_subscription_time;
DROP TABLE telegram_deliveries, telegram_accounts, key_news_subscriptions, competitor_subscriptions;
