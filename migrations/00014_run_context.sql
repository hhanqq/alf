-- Контекст и тип фоновых задач: индикатор показывает, для какой роли идёт разбор, и отличает поиск публикаций.

-- +goose Up
ALTER TABLE agent_runs ADD COLUMN user_role text;
UPDATE agent_runs ar SET user_role = u.role FROM users u WHERE u.id = ar.user_id;

ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_kind_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_kind_check CHECK (kind IN ('insight', 'chat', 'research'));
UPDATE agent_runs SET kind = 'research' WHERE id IN (SELECT run_id FROM research_sessions WHERE run_id IS NOT NULL);

CREATE INDEX agent_runs_story_idx ON agent_runs (company_id, user_role, story_id, id DESC) WHERE kind = 'insight';
CREATE INDEX agent_runs_user_idx ON agent_runs (user_id, id DESC);

-- +goose Down
DROP INDEX agent_runs_user_idx;
DROP INDEX agent_runs_story_idx;
UPDATE agent_runs SET kind = 'insight' WHERE kind = 'research';
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_kind_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_kind_check CHECK (kind IN ('insight', 'chat'));
ALTER TABLE agent_runs DROP COLUMN user_role;
