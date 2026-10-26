-- Квоты веб-поиска: запрос резервируется строкой pending до обращения к провайдеру, отказ по квоте
-- журналируется статусом quota. Дневной лимит считается по всем запускам.

-- +goose Up
ALTER TABLE web_requests DROP CONSTRAINT web_requests_status_check;
ALTER TABLE web_requests ADD CONSTRAINT web_requests_status_check
    CHECK (status IN ('pending', 'ok', 'limit', 'quota', 'error', 'blocked', 'restricted'));
CREATE INDEX web_requests_kind_created_idx ON web_requests (kind, created_at);

-- +goose Down
DROP INDEX web_requests_kind_created_idx;
DELETE FROM web_requests WHERE status = 'quota';
UPDATE web_requests SET status = 'error', error = coalesce(error, 'запрос не завершён') WHERE status = 'pending';
ALTER TABLE web_requests DROP CONSTRAINT web_requests_status_check;
ALTER TABLE web_requests ADD CONSTRAINT web_requests_status_check
    CHECK (status IN ('ok', 'limit', 'error', 'blocked', 'restricted'));
