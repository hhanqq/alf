-- Preliminary company/role impact; full insights remain separate and on demand.
-- +goose Up
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_kind_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_kind_check CHECK (kind IN ('insight', 'chat', 'research', 'assessment'));

CREATE TABLE impact_assessments (
    company_id text NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    user_role text NOT NULL,
    profile_hash text NOT NULL,
    story_id bigint NOT NULL REFERENCES stories(id) ON DELETE CASCADE,
    news_id bigint NOT NULL REFERENCES news(id) ON DELETE CASCADE,
    news_hash text NOT NULL,
    prompt_version text NOT NULL,
    model text NOT NULL,
    payload jsonb NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, user_role, profile_hash, story_id, prompt_version)
);

-- +goose Down
DROP TABLE impact_assessments;
UPDATE agent_runs SET kind='insight' WHERE kind='assessment';
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_kind_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_kind_check CHECK (kind IN ('insight', 'chat', 'research'));
