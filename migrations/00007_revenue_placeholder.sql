-- REVENUE_COMPANY = 1000 в выгрузке — технический заполнитель «нет данных». Новый импорт пишет NULL;
-- для БД, импортированной раньше, исправляем на месте: повторный импорт тех же CSV пропускается по контрольной сумме.

-- +goose Up
UPDATE companies SET revenue = NULL WHERE revenue = 1000;

-- +goose Down
SELECT 1;
