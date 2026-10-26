-- Поиск публикаций принадлежит пользователю: request_id уникален в пределах автора, а не всей роли компании.
-- Иначе коллега с тем же request_id получал бы ошибку вместо своего поиска.

-- +goose Up
ALTER TABLE research_sessions DROP CONSTRAINT research_sessions_company_id_user_role_request_id_key;
ALTER TABLE research_sessions ADD CONSTRAINT research_sessions_owner_request_key
    UNIQUE NULLS NOT DISTINCT (company_id, user_role, created_by, request_id);

-- +goose Down
UPDATE research_sessions r SET request_id = r.request_id || ':' || r.id
    WHERE EXISTS (SELECT 1 FROM research_sessions o WHERE o.company_id = r.company_id AND o.user_role = r.user_role
        AND o.request_id = r.request_id AND o.id < r.id);
ALTER TABLE research_sessions DROP CONSTRAINT research_sessions_owner_request_key;
ALTER TABLE research_sessions ADD CONSTRAINT research_sessions_company_id_user_role_request_id_key
    UNIQUE (company_id, user_role, request_id);
