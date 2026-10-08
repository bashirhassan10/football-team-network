-- Scores are recorded only after both teams confirm the same result.
CREATE TABLE IF NOT EXISTS match_result_submissions (
    match_request_id INTEGER NOT NULL REFERENCES match_requests(id) ON DELETE CASCADE,
    team_id INTEGER NOT NULL REFERENCES teams(id),
    sender_score INTEGER NOT NULL CHECK (sender_score >= 0 AND sender_score <= 99),
    receiver_score INTEGER NOT NULL CHECK (receiver_score >= 0 AND receiver_score <= 99),
    submitted_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (match_request_id, team_id)
);
CREATE TABLE IF NOT EXISTS match_results (
    match_request_id INTEGER PRIMARY KEY REFERENCES match_requests(id) ON DELETE CASCADE,
    sender_score INTEGER NOT NULL CHECK (sender_score >= 0 AND sender_score <= 99),
    receiver_score INTEGER NOT NULL CHECK (receiver_score >= 0 AND receiver_score <= 99),
    confirmed_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
