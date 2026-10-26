-- Настройки, которые меняются из интерфейса или при загрузке подготовленного снимка:
-- llm_api_key — ключ LLM проверяющего (пусто — LLM_API_KEY окружения ML);
-- prepared_captured_at — момент загруженного снимка: в режиме сохранённых материалов «сейчас» — этот момент.

-- +goose Up
CREATE TABLE app_settings (
    name       text PRIMARY KEY,
    value      text        NOT NULL,
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
DROP TABLE app_settings;
