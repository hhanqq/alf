-- Один пользователь — несколько компаний: выбор компании внутри сессии, как выбор роли.
-- users.company_id — компания по умолчанию; user_companies — остальные доступные компании и роли в каждой
-- (пусто — роли демо-компании). История чатов, ленты и разборы разделены по компании сессии.

-- +goose Up
CREATE TABLE user_companies (
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    company_id text   NOT NULL REFERENCES companies (id),
    roles      text[] NOT NULL DEFAULT '{}',
    position   int    NOT NULL DEFAULT 0, -- порядок на экране выбора
    PRIMARY KEY (user_id, company_id),
    CONSTRAINT user_companies_roles_known CHECK (roles <@ ARRAY[
        'owner', 'ceo', 'cfo', 'chief_accountant', 'treasurer',
        'commercial_director', 'procurement_head', 'logistics_head', 'foreign_trade_head', 'hr_director',
        'c_level', 'other']::text[])
);

-- +goose Down
DROP TABLE user_companies;
