-- Ручные события изолированы компанией и ролью; они не проходят общий news pipeline.
-- +goose Up
INSERT INTO sources (id, name, url, kind, trust, enabled)
VALUES ('manual', 'Добавлено вами', 'manual://user-events', 'demo', 0, false)
ON CONFLICT (id) DO NOTHING;

CREATE TABLE manual_events (
    story_id    bigint PRIMARY KEY REFERENCES stories (id) ON DELETE CASCADE,
    news_id     bigint NOT NULL UNIQUE REFERENCES news (id) ON DELETE CASCADE,
    company_id  text NOT NULL REFERENCES companies (id) ON DELETE CASCADE,
    user_role   text NOT NULL,
    created_by  bigint REFERENCES users (id),
    request_id  text NOT NULL,
    source_url  text NOT NULL DEFAULT '',
    created_at  timestamptz NOT NULL DEFAULT now(),
    UNIQUE (company_id, user_role, request_id)
);
CREATE INDEX manual_events_scope_idx ON manual_events (company_id, user_role, created_at DESC);

-- +goose Down
-- Не терять ACL сохранённых текстов при откате схемы.
-- +goose StatementBegin
DO $$ BEGIN
    IF EXISTS (SELECT 1 FROM manual_events) THEN
        RAISE EXCEPTION 'manual_events contains private texts; remove them explicitly before rolling back';
    END IF;
END $$;
-- +goose StatementEnd
DROP TABLE manual_events;
