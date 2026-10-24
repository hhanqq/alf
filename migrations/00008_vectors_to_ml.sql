-- Векторы, сходство и ранжирование перенесены в ML-сервис: backend хранит тексты, результаты и ленту.
-- Эмбеддинги профилей, новостей, сюжетов и чанков аналитики больше не нужны. Агент журналирует
-- поиск в собственном индексе шагом search.

-- +goose Up
DROP INDEX IF EXISTS company_profiles_embedding_idx;
DROP INDEX IF EXISTS stories_centroid_idx;
DROP INDEX IF EXISTS news_enrichment_embedding_idx;
DROP INDEX IF EXISTS analytics_chunks_embedding_idx;

ALTER TABLE company_profiles DROP COLUMN embedding;
ALTER TABLE stories DROP COLUMN centroid;
ALTER TABLE news_enrichment DROP COLUMN embedding;
ALTER TABLE analytics_chunks DROP COLUMN embedding;

ALTER TABLE agent_steps DROP CONSTRAINT agent_steps_kind_check;
ALTER TABLE agent_steps ADD CONSTRAINT agent_steps_kind_check
    CHECK (kind IN ('plan', 'tool', 'search', 'llm', 'check', 'final'));

-- +goose Down
DELETE FROM agent_steps WHERE kind = 'search';
ALTER TABLE agent_steps DROP CONSTRAINT agent_steps_kind_check;
ALTER TABLE agent_steps ADD CONSTRAINT agent_steps_kind_check
    CHECK (kind IN ('plan', 'tool', 'llm', 'check', 'final'));

ALTER TABLE company_profiles ADD COLUMN embedding vector(768);
ALTER TABLE stories ADD COLUMN centroid vector(768);
ALTER TABLE news_enrichment ADD COLUMN embedding vector(768);
ALTER TABLE analytics_chunks ADD COLUMN embedding vector(768);

CREATE INDEX company_profiles_embedding_idx ON company_profiles USING hnsw (embedding vector_cosine_ops);
CREATE INDEX stories_centroid_idx ON stories USING hnsw (centroid vector_cosine_ops);
CREATE INDEX news_enrichment_embedding_idx ON news_enrichment USING hnsw (embedding vector_cosine_ops);
CREATE INDEX analytics_chunks_embedding_idx ON analytics_chunks USING hnsw (embedding vector_cosine_ops);
