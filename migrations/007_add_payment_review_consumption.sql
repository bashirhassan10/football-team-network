ALTER TABLE payments
ADD COLUMN IF NOT EXISTS review_consumed_at TIMESTAMPTZ;

CREATE INDEX IF NOT EXISTS idx_payments_team_success_unconsumed
ON payments (team_id, paid_at DESC)
WHERE status = 'SUCCESS' AND review_consumed_at IS NULL;
