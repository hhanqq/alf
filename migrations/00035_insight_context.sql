-- +goose Up
CREATE TABLE insight_clarifications (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id text NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    user_id bigint NOT NULL REFERENCES users(id),
    user_role text NOT NULL,
    story_id bigint NOT NULL REFERENCES stories(id) ON DELETE CASCADE,
    insight_id bigint REFERENCES insights(id) ON DELETE SET NULL,
    request_id uuid NOT NULL,
    topic text NOT NULL DEFAULT '',
    subject text NOT NULL,
    statement text NOT NULL,
    valid_until date,
    created_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(user_id, request_id)
);
CREATE INDEX clarification_company_topic ON insight_clarifications(company_id, topic, id DESC);
-- Keep the original cache key for writes from the previous API during rollback.
ALTER TABLE insights
    ADD COLUMN context_key text NOT NULL DEFAULT '',
    ADD COLUMN base_profile_hash text,
    ADD COLUMN applied_context jsonb NOT NULL DEFAULT '[]';
CREATE INDEX insights_context_lookup ON insights
    (company_id, story_id, user_role, coalesce(base_profile_hash, profile_hash), context_key, id DESC);

-- +goose Down
DROP INDEX insights_context_lookup;
ALTER TABLE insights DROP COLUMN context_key, DROP COLUMN base_profile_hash, DROP COLUMN applied_context;
DROP TABLE insight_clarifications;
