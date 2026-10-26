-- +goose Up
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_kind_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_kind_check CHECK (kind IN ('insight','chat','research','assessment','preview'));
CREATE TABLE news_card_previews (
 news_id bigint NOT NULL REFERENCES news(id) ON DELETE CASCADE,
 content_hash text NOT NULL,
 max_chars integer NOT NULL CHECK (max_chars=140),
 prompt_version text NOT NULL,
 status text NOT NULL CHECK (status IN ('pending','ready','insufficient','error')),
 summary text NOT NULL DEFAULT '' CHECK (char_length(summary)<=140),
 source_snapshot jsonb NOT NULL,
 output jsonb NOT NULL DEFAULT '{}',
 run_id bigint REFERENCES agent_runs(id) ON DELETE SET NULL,
 lease_until timestamptz,
 attempt text NOT NULL,
 error_reason text NOT NULL DEFAULT '',
 created_at timestamptz NOT NULL DEFAULT now(),
 updated_at timestamptz NOT NULL DEFAULT now(),
 PRIMARY KEY(news_id,content_hash,max_chars,prompt_version)
);
-- +goose Down
DROP TABLE news_card_previews;
UPDATE agent_runs SET kind='assessment' WHERE kind='preview';
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_kind_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_kind_check CHECK (kind IN ('insight','chat','research','assessment'));
