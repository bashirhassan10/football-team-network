-- NFN staging schema migration: non-destructive deletion workflow preparation
-- Apply to staging first. No account is disabled or deleted by this migration.
ALTER TABLE teams ADD COLUMN IF NOT EXISTS deletion_pending_at TIMESTAMPTZ;

CREATE TABLE IF NOT EXISTS account_deletion_audit (
  id BIGSERIAL PRIMARY KEY,
  request_id BIGINT NOT NULL REFERENCES account_deletion_requests(id) ON DELETE RESTRICT,
  event_type TEXT NOT NULL CHECK (event_type IN (
    'REQUEST_RECEIVED','OWNERSHIP_VERIFIED','REVIEW_APPROVED',
    'DELETION_PREPARED','DELETION_CANCELLED','DELETION_COMPLETED','DELETION_FAILED'
  )),
  event_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  actor_type TEXT NOT NULL CHECK (actor_type IN ('TEAM','ADMIN','SYSTEM')),
  details JSONB NOT NULL DEFAULT '{}'::jsonb
);
CREATE INDEX IF NOT EXISTS idx_account_deletion_audit_request_time
 ON account_deletion_audit(request_id,event_at DESC);
-- Existing requests are deliberately not backfilled as though audited in real time.
-- Do not log email addresses, passwords, access tokens, or identity documents in details.
