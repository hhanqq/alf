-- Вход демо-пользователей по паролю. Хэш bcrypt заводит profiler из DEMO_PASSWORD; NULL — вход невозможен.

-- +goose Up
ALTER TABLE users ADD COLUMN password_hash text;

-- +goose Down
ALTER TABLE users DROP COLUMN password_hash;
