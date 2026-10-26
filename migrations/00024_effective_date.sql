-- Дата вступления изменения в силу из разметки ML (effective_date): скоринг не даёт событию затухать до этой даты
-- и 14 дней после. Без колонки поле терялось при записи и при пересчёте ленты.

-- +goose Up
ALTER TABLE news_enrichment ADD COLUMN effective_date date;

-- +goose Down
ALTER TABLE news_enrichment DROP COLUMN effective_date;
