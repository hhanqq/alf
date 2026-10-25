-- Разметка ML rank-v5: рынки события (закрытый список ml/app/markets.py) вместо кодов ОКВЭД «из головы модели»
-- и механизм влияния одной фразой. NULL в markets — старая разметка: скоринг сравнивает по классам ОКВЭД.

-- +goose Up
ALTER TABLE news_enrichment ADD COLUMN markets text[], ADD COLUMN impact text;

-- +goose Down
ALTER TABLE news_enrichment DROP COLUMN impact, DROP COLUMN markets;
