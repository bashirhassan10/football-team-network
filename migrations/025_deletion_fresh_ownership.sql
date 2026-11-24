-- Apply before deploying the fresh deletion-ownership handlers.
-- Existing requests must reauthenticate; no old session-only approval is promoted.
BEGIN;
ALTER TABLE public.account_deletion_requests ADD COLUMN IF NOT EXISTS ownership_verified_at TIMESTAMPTZ;
COMMIT;

