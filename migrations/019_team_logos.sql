-- Staging rollout: apply only to the staging database before enabling logo routes.
CREATE TABLE IF NOT EXISTS team_logos (
 team_id INTEGER PRIMARY KEY REFERENCES teams(id) ON DELETE CASCADE,
 content_type TEXT NOT NULL CHECK (content_type IN ('image/png','image/jpeg')),
 image_data BYTEA NOT NULL CHECK (octet_length(image_data) BETWEEN 1 AND 1048576),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
