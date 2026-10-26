-- Preserve the main migration history while accepting deployed role aliases.
-- Aliases are personalization identifiers, not additional access permissions.
-- +goose Up
ALTER TABLE users DROP CONSTRAINT users_roles_known;
ALTER TABLE users ADD CONSTRAINT users_roles_known CHECK (ARRAY[role] || roles <@ ARRAY[
    'owner', 'ceo', 'cfo', 'chief_accountant', 'treasurer',
    'commercial', 'procurement', 'logistics_head', 'foreign_trade', 'hr',
    'c_level', 'other', 'commercial_director', 'procurement_head', 'foreign_trade_head', 'hr_director']::text[]);

-- +goose Down
UPDATE users SET
    role = CASE role WHEN 'commercial_director' THEN 'commercial' WHEN 'procurement_head' THEN 'procurement'
                     WHEN 'foreign_trade_head' THEN 'foreign_trade' WHEN 'hr_director' THEN 'hr' ELSE role END,
    roles = ARRAY(SELECT CASE r WHEN 'commercial_director' THEN 'commercial' WHEN 'procurement_head' THEN 'procurement'
                               WHEN 'foreign_trade_head' THEN 'foreign_trade' WHEN 'hr_director' THEN 'hr' ELSE r END
                  FROM unnest(roles) AS r);
ALTER TABLE users DROP CONSTRAINT users_roles_known;
ALTER TABLE users ADD CONSTRAINT users_roles_known CHECK (ARRAY[role] || roles <@ ARRAY[
    'owner', 'ceo', 'cfo', 'chief_accountant', 'treasurer',
    'commercial', 'procurement', 'logistics_head', 'foreign_trade', 'hr',
    'c_level', 'other']::text[]);
