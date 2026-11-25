-- Apply to isolated staging before SESSION_TRACKING_ENABLED=true.
CREATE TABLE IF NOT EXISTS account_sessions (
 session_id text PRIMARY KEY CHECK (session_id ~ '^[0-9a-f]{64}$'),
 team_id integer NOT NULL REFERENCES teams(id),
 device_label text NOT NULL,
 created_at timestamptz NOT NULL DEFAULT NOW(),
 expires_at timestamptz NOT NULL,
 revoked_at timestamptz
);
CREATE INDEX IF NOT EXISTS account_sessions_owner ON account_sessions(team_id, expires_at);
CREATE TABLE IF NOT EXISTS security_action_attempts (
 team_id integer NOT NULL REFERENCES teams(id),
 purpose text NOT NULL CHECK(purpose IN ('REVOKE_ALL','DATA_EXPORT')),
 window_start timestamptz NOT NULL DEFAULT NOW(),
 attempts integer NOT NULL DEFAULT 1,
 PRIMARY KEY(team_id,purpose)
);
