-- Десять конкретных ролей и выбор роли внутри компании. users.roles — разрешённые роли пользователя
-- (пусто — только users.role), users.role — роль по умолчанию при входе. Активная роль — в подписанной cookie.
-- disabled_at — учётка отключена: не входит и не работает по ранее выданной cookie, её данные сохраняются.

-- +goose Up
ALTER TABLE users DROP CONSTRAINT users_role_check;
ALTER TABLE users ADD COLUMN roles text[] NOT NULL DEFAULT '{}';
ALTER TABLE users ADD COLUMN disabled_at timestamptz;
ALTER TABLE users ADD CONSTRAINT users_roles_known CHECK (ARRAY[role] || roles <@ ARRAY[
    'owner', 'ceo', 'cfo', 'chief_accountant', 'treasurer',
    'commercial', 'procurement', 'logistics_head', 'foreign_trade', 'hr',
    'c_level', 'other']::text[]);
ALTER TABLE users ADD CONSTRAINT users_role_allowed CHECK (cardinality(roles) = 0 OR role = ANY (roles));

-- +goose Down
ALTER TABLE users DROP CONSTRAINT users_role_allowed;
ALTER TABLE users DROP CONSTRAINT users_roles_known;
ALTER TABLE users DROP COLUMN disabled_at;
ALTER TABLE users DROP COLUMN roles;
UPDATE users SET role = 'other' WHERE role NOT IN ('owner', 'ceo', 'cfo', 'chief_accountant', 'treasurer', 'c_level', 'other');
ALTER TABLE users ADD CONSTRAINT users_role_check CHECK (role IN (
    'owner', 'ceo', 'cfo', 'chief_accountant', 'treasurer', 'c_level', 'other'));
