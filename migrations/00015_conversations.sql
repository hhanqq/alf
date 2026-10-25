-- История чата на сервере. Владелец диалога — пользователь; компания и роль — контекст, в котором диалог начат.
-- Ответ ассистента заводится сразу со статусом pending: принятый вопрос не теряется, если пользователь ушёл со страницы.

-- +goose Up
CREATE TABLE conversations (
    id          bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id     bigint      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    company_id  text        NOT NULL REFERENCES companies (id),
    user_role   text        NOT NULL,
    story_id    bigint      REFERENCES stories (id) ON DELETE SET NULL,
    insight_id  bigint      REFERENCES insights (id) ON DELETE SET NULL,
    title       text        NOT NULL DEFAULT '',
    client_id   text,       -- повторная отправка формы не создаёт второй диалог
    created_at  timestamptz NOT NULL DEFAULT now(),
    updated_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (user_id, client_id)
);
CREATE INDEX conversations_owner_idx ON conversations (user_id, company_id, updated_at DESC, id DESC);

CREATE TABLE messages (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    conversation_id bigint      NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    author          text        NOT NULL CHECK (author IN ('user', 'assistant')),
    text            text        NOT NULL DEFAULT '',
    payload         jsonb,      -- ответ ассистента: утверждения, проверка, источники
    status          text        NOT NULL DEFAULT 'done' CHECK (status IN ('pending', 'done', 'error')),
    reply_to        bigint      REFERENCES messages (id) ON DELETE CASCADE,
    run_id          bigint      REFERENCES agent_runs (id),
    client_id       text,       -- повторная отправка вопроса не создаёт дубль и второй запуск
    created_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE (conversation_id, client_id)
);
CREATE INDEX messages_conversation_idx ON messages (conversation_id, id);
CREATE INDEX messages_pending_idx ON messages (status) WHERE status = 'pending';

-- +goose Down
DROP TABLE messages;
DROP TABLE conversations;
