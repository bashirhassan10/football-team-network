-- NFN staging proposal: independent team accounts with one football division and age band each.
-- This migration is additive. It does not classify existing teams by assumption.
-- IMPORTANT: Review and apply only to the Staging database after backend compatibility is ready.
ALTER TABLE teams ADD COLUMN IF NOT EXISTS football_division VARCHAR(16);
ALTER TABLE teams ADD COLUMN IF NOT EXISTS age_category VARCHAR(16);

ALTER TABLE teams DROP CONSTRAINT IF EXISTS teams_football_division_check;
ALTER TABLE teams ADD CONSTRAINT teams_football_division_check
  CHECK (football_division IS NULL OR football_division IN ('MENS', 'WOMENS'));

ALTER TABLE teams DROP CONSTRAINT IF EXISTS teams_age_category_check;
ALTER TABLE teams ADD CONSTRAINT teams_age_category_check
  CHECK (age_category IS NULL OR age_category IN ('U13', 'U15', 'U17', 'U20', 'SENIOR'));

COMMENT ON COLUMN teams.football_division IS
  'Team football division; NULL means existing team has not yet selected a division.';
COMMENT ON COLUMN teams.age_category IS
  'One age category per independently registered team; NULL means not yet classified.';
-- Existing Normal Team / Academy values remain untouched until an explicit migration plan.
