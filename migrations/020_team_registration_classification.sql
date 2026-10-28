-- Classification is independent of NFN team verification.
-- Existing teams remain unclassified until an admin explicitly reviews evidence.
ALTER TABLE teams ADD COLUMN IF NOT EXISTS registration_classification VARCHAR(32) NOT NULL DEFAULT 'UNCLASSIFIED';
ALTER TABLE teams DROP CONSTRAINT IF EXISTS teams_registration_classification_check;
ALTER TABLE teams ADD CONSTRAINT teams_registration_classification_check
  CHECK (registration_classification IN ('UNCLASSIFIED', 'GRASSROOTS', 'OFFICIALLY_REGISTERED'));
COMMENT ON COLUMN teams.registration_classification IS 'Admin-reviewed registration evidence; never inferred from general verification status.';
