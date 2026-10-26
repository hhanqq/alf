-- Один набор кодов ролей: длинные коды интерфейса и ML (commercial_director, procurement_head, foreign_trade_head,
-- hr_director). Короткие коды первой версии backend (commercial, procurement, foreign_trade, hr) переводятся
-- в длинные во всех таблицах. Если у строки уже есть двойник с длинным кодом (те же ключи), короткая удаляется:
-- веса ролей одинаковые, и содержимое совпадает.

-- +goose Up
CREATE TEMP TABLE role_map (short text PRIMARY KEY, long text NOT NULL) ON COMMIT DROP;
INSERT INTO role_map VALUES ('commercial', 'commercial_director'), ('procurement', 'procurement_head'),
    ('foreign_trade', 'foreign_trade_head'), ('hr', 'hr_director');

DELETE FROM feed_items s USING role_map m WHERE s.user_role = m.short AND EXISTS (
    SELECT 1 FROM feed_items l WHERE l.company_id = s.company_id AND l.user_role = m.long AND l.story_id = s.story_id);
UPDATE feed_items f SET user_role = m.long FROM role_map m WHERE f.user_role = m.short;

DELETE FROM insights s USING role_map m WHERE s.user_role = m.short AND EXISTS (
    SELECT 1 FROM insights l WHERE l.story_id = s.story_id AND l.profile_hash = s.profile_hash AND l.user_role = m.long);
UPDATE insights i SET user_role = m.long FROM role_map m WHERE i.user_role = m.short;

DELETE FROM impact_assessments s USING role_map m WHERE s.user_role = m.short AND EXISTS (
    SELECT 1 FROM impact_assessments l WHERE l.company_id = s.company_id AND l.user_role = m.long
        AND l.profile_hash = s.profile_hash AND l.story_id = s.story_id AND l.prompt_version = s.prompt_version);
UPDATE impact_assessments a SET user_role = m.long FROM role_map m WHERE a.user_role = m.short;

-- Запросы пользователей не удаляются: у двойника с длинным кодом request_id получает суффикс.
UPDATE manual_events e SET user_role = m.long,
    request_id = CASE WHEN EXISTS (SELECT 1 FROM manual_events l WHERE l.company_id = e.company_id AND l.user_role = m.long
        AND l.request_id = e.request_id) THEN e.request_id || ':' || m.short ELSE e.request_id END
    FROM role_map m WHERE e.user_role = m.short;
UPDATE research_sessions r SET user_role = m.long,
    request_id = CASE WHEN EXISTS (SELECT 1 FROM research_sessions l WHERE l.company_id = r.company_id AND l.user_role = m.long
        AND l.request_id = r.request_id) THEN r.request_id || ':' || m.short ELSE r.request_id END
    FROM role_map m WHERE r.user_role = m.short;

UPDATE agent_runs r SET user_role = m.long FROM role_map m WHERE r.user_role = m.short;
UPDATE conversations c SET user_role = m.long FROM role_map m WHERE c.user_role = m.short;

UPDATE users u SET role = coalesce((SELECT long FROM role_map WHERE short = u.role), u.role),
    roles = ARRAY(SELECT code FROM (
            SELECT coalesce(m.long, r) AS code, min(n) AS pos
            FROM unnest(u.roles) WITH ORDINALITY AS t(r, n) LEFT JOIN role_map m ON m.short = r
            GROUP BY 1) x
        ORDER BY pos);
ALTER TABLE users DROP CONSTRAINT users_roles_known;
ALTER TABLE users ADD CONSTRAINT users_roles_known CHECK (ARRAY[role] || roles <@ ARRAY[
    'owner', 'ceo', 'cfo', 'chief_accountant', 'treasurer',
    'commercial_director', 'procurement_head', 'logistics_head', 'foreign_trade_head', 'hr_director',
    'c_level', 'other']::text[]);

-- +goose Down
-- Данные остаются с длинными кодами: схема 00017 их принимает.
ALTER TABLE users DROP CONSTRAINT users_roles_known;
ALTER TABLE users ADD CONSTRAINT users_roles_known CHECK (ARRAY[role] || roles <@ ARRAY[
    'owner', 'ceo', 'cfo', 'chief_accountant', 'treasurer',
    'commercial', 'procurement', 'logistics_head', 'foreign_trade', 'hr',
    'c_level', 'other', 'commercial_director', 'procurement_head', 'foreign_trade_head', 'hr_director']::text[]);
