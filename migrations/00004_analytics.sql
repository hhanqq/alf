-- Аналитика Альфа-Банка: документы, чанки для RAG, структурированные прогнозы (house view).

-- +goose Up
CREATE TABLE analytics_docs (
    id           text PRIMARY KEY,                 -- slug: keyrate-2026-09-11
    title        text    NOT NULL,
    published_on date    NOT NULL,
    topic        text    NOT NULL,                 -- key_rate, inflation, consumption, bonds, gold, steel ...
    factors      text[]  NOT NULL DEFAULT '{}',     -- факторы влияния из taxonomy: по ним агент ищет позицию банка
    file_name    text    NOT NULL,
    pages        integer NOT NULL,
    stale        boolean NOT NULL DEFAULT false    -- устаревший материал: агент обязан это оговорить
);

CREATE TABLE analytics_chunks (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    doc_id    text    NOT NULL REFERENCES analytics_docs (id) ON DELETE CASCADE,
    page      integer NOT NULL,
    kind      text    NOT NULL CHECK (kind IN ('thesis', 'text', 'table', 'chart')),
    origin    text    NOT NULL CHECK (origin IN ('digest', 'ocr')), -- digest — тезисы команды, ocr — распознанный текст
    content   text    NOT NULL,
    embedding vector(768)
);

CREATE UNIQUE INDEX analytics_chunks_content_idx ON analytics_chunks (doc_id, md5(content));

CREATE INDEX analytics_chunks_doc_id_idx ON analytics_chunks (doc_id, page);
CREATE INDEX analytics_chunks_embedding_idx ON analytics_chunks USING hnsw (embedding vector_cosine_ops);

CREATE TABLE bank_forecasts (
    id        bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    indicator text    NOT NULL,                    -- key_rate_eop, cpi_dec_dec, usd_rub_eop, cny_rub_eop, gdp_yoy ...
    period    text    NOT NULL,                    -- 2026, 2027, 2026-10 ...
    value     numeric NOT NULL,
    unit      text    NOT NULL,                    -- pct, rub
    doc_id    text    NOT NULL REFERENCES analytics_docs (id) ON DELETE CASCADE,
    page      integer NOT NULL,
    note      text,
    UNIQUE (indicator, period, doc_id)
);

-- Рыночные данные ЦБ: ключевая ставка и официальные курсы. «Другой разрез» для агента и интерфейса.
CREATE TABLE market_data (
    indicator text    NOT NULL,                    -- key_rate, usd_rub, cny_rub, eur_rub ...
    date      date    NOT NULL,
    value     numeric NOT NULL,
    source    text    NOT NULL,
    PRIMARY KEY (indicator, date)
);

-- +goose Down
DROP TABLE market_data;
DROP TABLE bank_forecasts;
DROP TABLE analytics_chunks;
DROP TABLE analytics_docs;
