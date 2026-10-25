-- Веб-поиск по запросу пользователя: происхождение публикаций из веба, журнал внешних запросов и стадии поиска.

-- +goose Up
ALTER TABLE sources DROP CONSTRAINT sources_kind_check;
ALTER TABLE sources ADD CONSTRAINT sources_kind_check CHECK (kind IN ('rss', 'demo', 'web'));
-- Не опрашивается сборщиком: публикации попадают сюда только по выбору пользователя из веб-поиска.
INSERT INTO sources (id, name, url, kind, trust, enabled)
VALUES ('web', 'Веб-поиск', 'web://search', 'web', 0.8, false)
ON CONFLICT (id) DO UPDATE SET kind = 'web'; -- после отката источник был переведён в demo

-- full — прочитан текст страницы, snippet — доступен только анонс или поисковый фрагмент.
ALTER TABLE news ADD COLUMN content_scope text CHECK (content_scope IN ('full', 'snippet'));
-- Реальный сайт публикации (для web-источника name общий).
ALTER TABLE news ADD COLUMN site text;

-- Каждый внешний запрос запуска: что ушло провайдеру (проверка утечки закрытых данных) и что вернулось.
-- Кандидаты ML принимаются, только если их ссылки есть в выдаче этого запуска.
CREATE TABLE web_requests (
    id         bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    run_id     bigint      NOT NULL REFERENCES agent_runs (id) ON DELETE CASCADE,
    kind       text        NOT NULL CHECK (kind IN ('search', 'fetch')),
    query      text        NOT NULL,           -- поисковый запрос или ссылка
    period     text        NOT NULL DEFAULT '',
    status     text        NOT NULL CHECK (status IN ('ok', 'limit', 'error', 'blocked', 'restricted')),
    results    jsonb       NOT NULL DEFAULT '[]', -- выдача поиска или метаданные страницы (без текста)
    error      text,
    created_at timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX web_requests_run_idx ON web_requests (run_id, kind);

-- Стадии поиска: searching → checking → ready / ambiguous / not_confirmed / error.
-- ready с ambiguous = true — прежний поиск по корпусу с несколькими вариантами.
ALTER TABLE research_sessions DROP CONSTRAINT research_sessions_status_check;
ALTER TABLE research_sessions ADD CONSTRAINT research_sessions_status_check
    CHECK (status IN ('searching', 'checking', 'ready', 'ambiguous', 'not_confirmed', 'error'));
ALTER TABLE research_sessions ADD COLUMN search_scope text NOT NULL DEFAULT 'corpus' CHECK (search_scope IN ('corpus', 'web'));
ALTER TABLE research_sessions ADD COLUMN outcome text CHECK (outcome IN ('confirmed', 'ambiguous', 'not_confirmed'));
ALTER TABLE research_sessions ADD COLUMN web_candidates jsonb NOT NULL DEFAULT '[]';
ALTER TABLE research_sessions ADD COLUMN error_reason text;
ALTER TABLE research_sessions ADD COLUMN selected_url text;
CREATE INDEX research_sessions_run_idx ON research_sessions (run_id);

-- +goose Down
DROP INDEX research_sessions_run_idx;
ALTER TABLE research_sessions DROP COLUMN selected_url;
ALTER TABLE research_sessions DROP COLUMN error_reason;
ALTER TABLE research_sessions DROP COLUMN web_candidates;
ALTER TABLE research_sessions DROP COLUMN outcome;
ALTER TABLE research_sessions DROP COLUMN search_scope;
UPDATE research_sessions SET status = 'ready' WHERE status IN ('ambiguous', 'not_confirmed');
UPDATE research_sessions SET status = 'searching' WHERE status = 'checking';
ALTER TABLE research_sessions DROP CONSTRAINT research_sessions_status_check;
ALTER TABLE research_sessions ADD CONSTRAINT research_sessions_status_check CHECK (status IN ('searching', 'ready', 'error'));
DROP TABLE web_requests;
ALTER TABLE news DROP COLUMN site;
ALTER TABLE news DROP COLUMN content_scope;
-- Публикации из веба остаются в news: источник переводится в demo, чтобы не нарушить ссылки сюжетов и разборов.
UPDATE sources SET kind = 'demo' WHERE kind = 'web';
ALTER TABLE sources DROP CONSTRAINT sources_kind_check;
ALTER TABLE sources ADD CONSTRAINT sources_kind_check CHECK (kind IN ('rss', 'demo'));
