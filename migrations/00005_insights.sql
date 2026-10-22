-- Персональная лента, инсайты, трасса агента, обратная связь, расход LLM.

-- +goose Up
CREATE TABLE feed_items (
    company_id      text        NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    user_role       text        NOT NULL,
    story_id        bigint      NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    news_id         bigint      NOT NULL REFERENCES news (id) ON DELETE CASCADE, -- представитель сюжета
    score           real        NOT NULL,
    score_breakdown jsonb       NOT NULL,          -- вклад факторов: блок «почему вам»
    created_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (company_id, user_role, story_id)
);

CREATE INDEX feed_items_rank_idx ON feed_items (company_id, user_role, score DESC);

CREATE TABLE agent_runs (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id  text        NOT NULL REFERENCES companies (id),
    user_id     bigint REFERENCES users (id),      -- NULL для прегенерации pipeline
    story_id    bigint REFERENCES stories (id),
    news_id     bigint REFERENCES news (id),
    kind        text        NOT NULL CHECK (kind IN ('insight', 'chat')),
    status      text        NOT NULL DEFAULT 'running' CHECK (status IN ('running', 'done', 'failed')),
    started_at  timestamptz NOT NULL DEFAULT now(),
    finished_at timestamptz,
    tokens_in   integer     NOT NULL DEFAULT 0,
    tokens_out  integer     NOT NULL DEFAULT 0,
    cost_rub    numeric(10, 4) NOT NULL DEFAULT 0,
    error       text
);

-- Каждый шаг агента: план, вызов инструмента, вызов LLM, самопроверка. Трассировка и журнал безопасности.
-- seq не уникален: параллельные вызовы инструментов могут получить один номер, трасса упорядочивается по (seq, id).
CREATE TABLE agent_steps (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_id      bigint      NOT NULL REFERENCES agent_runs (id) ON DELETE CASCADE,
    seq         integer     NOT NULL,
    kind        text        NOT NULL CHECK (kind IN ('plan', 'tool', 'llm', 'check', 'final')),
    tool        text,
    args        jsonb,
    result      jsonb,
    error       text,
    tokens_in   integer     NOT NULL DEFAULT 0,
    tokens_out  integer     NOT NULL DEFAULT 0,
    cost_rub    numeric(10, 4) NOT NULL DEFAULT 0,
    duration_ms integer,
    created_at  timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX agent_steps_run_idx ON agent_steps (run_id, seq, id);

-- payload — JSON по схеме инсайта (contracts). Кэш по (story_id, profile_hash, user_role).
CREATE TABLE insights (
    id             bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    company_id     text        NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    user_role      text        NOT NULL,
    story_id       bigint      NOT NULL REFERENCES stories (id) ON DELETE CASCADE,
    profile_hash   text        NOT NULL,
    payload        jsonb       NOT NULL,
    validation     jsonb       NOT NULL DEFAULT '{}', -- проверка источников backend: что отброшено и почему
    model          text        NOT NULL,
    prompt_version text        NOT NULL,
    agent_run_id   bigint REFERENCES agent_runs (id),
    created_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (story_id, profile_hash, user_role)
);

CREATE INDEX insights_company_idx ON insights (company_id, created_at DESC);

CREATE TABLE feedback (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id    bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    insight_id bigint      NOT NULL REFERENCES insights (id) ON DELETE CASCADE,
    rating     smallint    NOT NULL CHECK (rating IN (-1, 1)),
    reason     text,                               -- not_relevant, wrong_facts, too_generic, useful ...
    comment    text,
    created_at timestamptz NOT NULL DEFAULT now()
);

-- Учёт расхода по общему ключу: 500 руб. в день на команду.
CREATE TABLE llm_usage (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    model      text        NOT NULL,
    purpose    text        NOT NULL,               -- enrich, insight, chat, ocr, judge
    tokens_in  integer     NOT NULL,
    tokens_out integer     NOT NULL,
    cost_rub   numeric(10, 4) NOT NULL,
    run_id     bigint REFERENCES agent_runs (id) ON DELETE SET NULL,
    created_at timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX llm_usage_created_at_idx ON llm_usage (created_at);

-- +goose Down
DROP TABLE llm_usage;
DROP TABLE feedback;
DROP TABLE insights;
DROP TABLE agent_steps;
DROP TABLE agent_runs;
DROP TABLE feed_items;
