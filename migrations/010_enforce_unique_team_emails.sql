-- Enforce one account per email, case-insensitively.
--
-- This migration intentionally fails if duplicate normalized emails already
-- exist. Resolve those account identities explicitly before applying it;
-- never delete or merge team records automatically.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM teams
        WHERE email IS NOT NULL AND BTRIM(email) <> ''
        GROUP BY LOWER(BTRIM(email))
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'cannot enforce unique team emails: duplicate normalized emails exist';
    END IF;
END $$;

UPDATE teams
SET email = LOWER(BTRIM(email))
WHERE email IS NOT NULL;

CREATE UNIQUE INDEX IF NOT EXISTS teams_email_lower_unique
    ON teams (LOWER(email))
    WHERE email IS NOT NULL AND BTRIM(email) <> '';
