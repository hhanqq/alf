-- Новости: источники, сырые публикации, обогащение от ML, сюжеты (кластеры дублей).

-- +goose Up
CREATE TABLE sources (
    id              text PRIMARY KEY,              -- slug: rbc, interfax, cbr-press ...
    name            text        NOT NULL,
    url             text        NOT NULL UNIQUE,
    kind            text        NOT NULL CHECK (kind IN ('rss', 'demo')),
    trust           real        NOT NULL DEFAULT 1, -- вес источника в скоринге
    enabled         boolean     NOT NULL DEFAULT true,
    etag            text,
    last_modified   text,
    last_fetched_at timestamptz,
    last_error      text
);

-- Ленты проверены 22.10.2026. Только RSS: HTML не парсим, пейволы не обходим.
INSERT INTO sources (id, name, url, kind, trust) VALUES
    ('rbc', 'РБК', 'https://rssexport.rbc.ru/rbcnews/news/30/full.rss', 'rss', 1.0),
    ('interfax', 'Интерфакс', 'https://www.interfax.ru/rss.asp', 'rss', 1.0),
    ('kommersant-business', 'Коммерсантъ. Бизнес', 'https://www.kommersant.ru/RSS/section-business.xml', 'rss', 1.0),
    ('kommersant-economics', 'Коммерсантъ. Экономика', 'https://www.kommersant.ru/RSS/section-economics.xml', 'rss', 1.0),
    ('kommersant-finance', 'Коммерсантъ. Финансы', 'https://www.kommersant.ru/RSS/section-finance.xml', 'rss', 1.0),
    ('vedomosti-business', 'Ведомости. Бизнес', 'https://www.vedomosti.ru/rss/rubric/business.xml', 'rss', 1.0),
    ('vedomosti-economics', 'Ведомости. Экономика', 'https://www.vedomosti.ru/rss/rubric/economics.xml', 'rss', 1.0),
    ('vedomosti-finance', 'Ведомости. Финансы', 'https://www.vedomosti.ru/rss/rubric/finance.xml', 'rss', 1.0),
    ('tass', 'ТАСС', 'https://tass.ru/rss/v2.xml', 'rss', 0.8),
    ('prime', 'ПРАЙМ', 'https://1prime.ru/export/rss2/index.xml', 'rss', 1.0),
    ('finam', 'Финам. Новости компаний', 'https://www.finam.ru/analysis/conews/rsspoint/', 'rss', 0.9),
    ('lenta-economics', 'Lenta.ru. Экономика', 'https://lenta.ru/rss/news/economics', 'rss', 0.8),
    ('cbr-events', 'Банк России. События', 'https://www.cbr.ru/rss/eventrss', 'rss', 1.2),
    ('cbr-press', 'Банк России. Пресс-релизы', 'https://www.cbr.ru/rss/RssPress', 'rss', 1.2),
    ('government', 'Правительство России', 'http://government.ru/all/rss/', 'rss', 1.1),
    ('moex', 'Московская биржа', 'https://www.moex.com/export/news.aspx?cat=100', 'rss', 0.9),
    ('demo', 'Демо-новости (синтетические)', 'seed/demo_news.json', 'demo', 1.0);

-- ТАСС отвечает 403 автоматическим клиентам (защита от ботов). Не обходим: источник выключен.
UPDATE sources SET enabled = false WHERE id = 'tass';

CREATE TABLE stories (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    title         text        NOT NULL,
    first_seen_at timestamptz NOT NULL DEFAULT now(),
    last_seen_at  timestamptz NOT NULL DEFAULT now(),
    centroid      vector(768)
);

CREATE INDEX stories_last_seen_at_idx ON stories (last_seen_at DESC);
CREATE INDEX stories_centroid_idx ON stories USING hnsw (centroid vector_cosine_ops);

-- status — очередь pipeline: воркеры берут строки через FOR UPDATE SKIP LOCKED.
CREATE TABLE news (
    id            bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    source_id     text        NOT NULL REFERENCES sources (id),
    guid          text,
    url           text        NOT NULL UNIQUE,     -- нормализованный URL, ключ дедупликации
    title         text        NOT NULL,
    summary       text,                            -- лид из ленты, показываем пользователю
    body          text,                            -- полный текст, если лента его отдаёт; только для анализа
    published_at  timestamptz,
    fetched_at    timestamptz NOT NULL DEFAULT now(),
    title_simhash bigint,                          -- почти-дубли заголовков
    story_id      bigint REFERENCES stories (id),
    status        text        NOT NULL DEFAULT 'new' CHECK (status IN (
                      'new', 'enriched', 'matched', 'skipped', 'failed')),
    attempts      integer     NOT NULL DEFAULT 0,
    claimed_at    timestamptz,                     -- воркер взял в обработку; через 5 минут снова доступна
    last_error    text
);

CREATE INDEX news_status_idx ON news (status, fetched_at);
CREATE INDEX news_published_at_idx ON news (published_at DESC);
CREATE INDEX news_story_id_idx ON news (story_id);

-- Результат /enrich и /embed. Схему полей согласуем с ML.
CREATE TABLE news_enrichment (
    news_id         bigint PRIMARY KEY REFERENCES news (id) ON DELETE CASCADE,
    relevant        boolean     NOT NULL DEFAULT true, -- деловая новость; false — отсеяна префильтром или ML
    event_type      text,
    okved_sections  char(1)[]   NOT NULL DEFAULT '{}',
    okved_divisions smallint[]  NOT NULL DEFAULT '{}',
    entities        jsonb       NOT NULL DEFAULT '[]',
    countries       text[]      NOT NULL DEFAULT '{}',
    currencies      text[]      NOT NULL DEFAULT '{}',
    commodities     text[]      NOT NULL DEFAULT '{}',
    factors         text[]      NOT NULL DEFAULT '{}', -- факторы влияния из taxonomy: key_rate, fx, inflation ...
    key_facts       jsonb       NOT NULL DEFAULT '[]',
    importance      real,
    embedding       vector(768),
    model           text,
    prompt_version  text,
    created_at      timestamptz NOT NULL DEFAULT now()
);

CREATE INDEX news_enrichment_sections_idx ON news_enrichment USING gin (okved_sections);
CREATE INDEX news_enrichment_factors_idx ON news_enrichment USING gin (factors);
CREATE INDEX news_enrichment_countries_idx ON news_enrichment USING gin (countries);
CREATE INDEX news_enrichment_embedding_idx ON news_enrichment USING hnsw (embedding vector_cosine_ops);

-- +goose Down
DROP TABLE news_enrichment;
DROP TABLE news;
DROP TABLE stories;
DROP TABLE sources;
