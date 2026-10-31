-- Additive release migration reconstructed from the verified Staging schema.
-- Apply only after reviewing against the target database; never copy Staging rows.
CREATE TABLE IF NOT EXISTS match_chat_reads (
  match_request_id integer NOT NULL REFERENCES match_requests(id) ON DELETE CASCADE,
  team_id integer NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  last_read_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (match_request_id, team_id)
);

CREATE TABLE IF NOT EXISTS match_team_completions (
  match_request_id integer NOT NULL REFERENCES match_requests(id) ON DELETE CASCADE,
  team_id integer NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
  completed_at timestamptz NOT NULL DEFAULT now(),
  PRIMARY KEY (match_request_id, team_id)
);
