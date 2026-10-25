-- Запуск разбора больше не отменяется уходом пользователя: он доводится до конца в фоне.
-- Прервать его может только остановка api — такой запуск получает статус cancelled и не считается сбоем.

-- +goose Up
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_status_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_status_check
    CHECK (status IN ('running', 'done', 'failed', 'cancelled'));

-- +goose Down
UPDATE agent_runs SET status = 'failed' WHERE status = 'cancelled';
ALTER TABLE agent_runs DROP CONSTRAINT agent_runs_status_check;
ALTER TABLE agent_runs ADD CONSTRAINT agent_runs_status_check
    CHECK (status IN ('running', 'done', 'failed'));
