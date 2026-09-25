CREATE TABLE IF NOT EXISTS match_requests (
    id SERIAL PRIMARY KEY,

    sender_team_id INTEGER NOT NULL,
    receiver_team_id INTEGER NOT NULL,

    match_date TIMESTAMP NOT NULL,
    location TEXT NOT NULL,
    message TEXT,

    status VARCHAR NOT NULL DEFAULT 'PENDING',

    created_at TIMESTAMP NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP,

    CONSTRAINT match_requests_sender_team_id_fkey
        FOREIGN KEY (sender_team_id)
        REFERENCES teams(id),

    CONSTRAINT match_requests_receiver_team_id_fkey
        FOREIGN KEY (receiver_team_id)
        REFERENCES teams(id)
);
