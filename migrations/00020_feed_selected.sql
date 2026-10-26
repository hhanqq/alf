-- Строки ленты, открытые пользователем явно (выбор публикации в исследовании, ручное событие), помечаются
-- selected: пересбор ленты в pipeline их не удаляет, а только обновляет балл, если ML ранжирует сюжет.

-- +goose Up
ALTER TABLE feed_items ADD COLUMN selected boolean NOT NULL DEFAULT false;

-- Существующие выборы: по ручным событиям и сессиям исследования, а также по тексту причины выбора
-- в строке без балла (сессия могла выбрать другой сюжет позже).
UPDATE feed_items f SET selected = true
WHERE EXISTS (SELECT 1 FROM manual_events m
              WHERE m.company_id = f.company_id AND m.user_role = f.user_role AND m.story_id = f.story_id)
   OR EXISTS (SELECT 1 FROM research_sessions r
              WHERE r.company_id = f.company_id AND r.user_role = f.user_role AND r.selected_story_id = f.story_id)
   OR (f.score = 0 AND f.score_breakdown -> 'reasons' ?| ARRAY[
        'Выбрано по запросу пользователя. Значимость для компании ещё не оценена.',
        'Найдено веб-поиском по запросу пользователя. Значимость для компании ещё не оценена.']);

-- +goose Down
ALTER TABLE feed_items DROP COLUMN selected;
