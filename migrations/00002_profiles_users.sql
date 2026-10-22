-- Профиль компании для персонализации и демо-пользователи.
-- Размерность эмбеддингов 768 — intfloat/multilingual-e5-base. При смене модели меняется миграцией.

-- +goose Up
CREATE EXTENSION IF NOT EXISTS vector;

CREATE TABLE company_profiles (
    company_id   text PRIMARY KEY REFERENCES companies (id) ON DELETE CASCADE,
    features     jsonb       NOT NULL,             -- признаки: отрасль, продукты, экспозиции, контрагенты
    profile_text text        NOT NULL,             -- текст для эмбеддинга и промптов
    profile_hash text        NOT NULL,             -- ключ кэша инсайтов
    embedding    vector(768),
    updated_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX company_profiles_embedding_idx ON company_profiles USING hnsw (embedding vector_cosine_ops);

-- Сервис для людей, а не для юрлиц: у компании несколько пользователей с разными ролями.
CREATE TABLE users (
    id           bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    login        text        NOT NULL UNIQUE,
    display_name text        NOT NULL,
    role         text        NOT NULL CHECK (role IN (
                     'owner', 'ceo', 'cfo', 'chief_accountant', 'treasurer', 'c_level', 'other')),
    company_id   text        NOT NULL REFERENCES companies (id),
    created_at   timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX users_company_id_idx ON users (company_id);

-- +goose Down
DROP TABLE users;
DROP TABLE company_profiles;
