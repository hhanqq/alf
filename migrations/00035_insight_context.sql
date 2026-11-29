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
ALTER TABLE insights
    DROP CONSTRAINT insights_story_id_profile_hash_user_role_key,
    ADD COLUMN context_key text NOT NULL DEFAULT '',
    ADD COLUMN applied_context jsonb NOT NULL DEFAULT '[]',
    ADD UNIQUE(company_id, story_id, profile_hash, user_role, context_key);

-- +goose Down
-- Restoring the old uniqueness rule fails transactionally if multiple versions exist.
ALTER TABLE insights
    DROP COLUMN context_key,
    DROP COLUMN applied_context,
    ADD UNIQUE(story_id, profile_hash, user_role);
DROP TABLE insight_clarifications;
