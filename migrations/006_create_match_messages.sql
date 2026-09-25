CREATE TABLE IF NOT EXISTS match_messages (
    id SERIAL PRIMARY KEY,

    match_request_id INTEGER NOT NULL,
    sender_team_id INTEGER NOT NULL,
    message TEXT NOT NULL,

    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT match_messages_match_request_id_fkey
        FOREIGN KEY (match_request_id)
        REFERENCES match_requests(id),

    CONSTRAINT match_messages_sender_team_id_fkey
        FOREIGN KEY (sender_team_id)
        REFERENCES teams(id)
);
