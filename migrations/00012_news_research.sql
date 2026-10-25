-- Запросы пользователя используются для поиска публикаций, а не становятся новостными фактами.
-- +goose Up
CREATE TABLE research_sessions (
    id bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id text NOT NULL REFERENCES companies(id) ON DELETE CASCADE,
    user_role text NOT NULL,
    created_by bigint REFERENCES users(id),
    request_id text NOT NULL,
    query text NOT NULL,
    question text NOT NULL DEFAULT '',
    status text NOT NULL DEFAULT 'searching' CHECK(status IN ('searching','ready','error')),
    matches jsonb NOT NULL DEFAULT '[]',
    ambiguous boolean NOT NULL DEFAULT false,
    selected_story_id bigint REFERENCES stories(id),
    run_id bigint REFERENCES agent_runs(id),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE(company_id,user_role,request_id)
);
CREATE INDEX research_sessions_context_idx ON research_sessions(company_id,user_role,selected_story_id,updated_at DESC);

-- +goose Down
DROP TABLE research_sessions;
