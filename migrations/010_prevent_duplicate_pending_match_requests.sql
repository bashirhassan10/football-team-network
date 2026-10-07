-- Prevent duplicate pending match requests between the same two teams.
--
-- The team pair is treated as unordered, so while A -> B is pending,
-- B -> A is also blocked. Historical or processed requests are unaffected.
-- This migration intentionally fails if duplicate pending pairs already exist;
-- resolve those records explicitly rather than deleting match history automatically.
DO $$
BEGIN
    IF EXISTS (
        SELECT 1
        FROM match_requests
        WHERE status = 'PENDING'
        GROUP BY LEAST(sender_team_id, receiver_team_id),
                 GREATEST(sender_team_id, receiver_team_id)
        HAVING COUNT(*) > 1
    ) THEN
        RAISE EXCEPTION 'cannot enforce unique pending match requests: duplicate pending team pairs exist';
    END IF;
END $$;

CREATE UNIQUE INDEX IF NOT EXISTS match_requests_pending_team_pair_unique
    ON match_requests (
        LEAST(sender_team_id, receiver_team_id),
        GREATEST(sender_team_id, receiver_team_id)
    )
    WHERE status = 'PENDING';
