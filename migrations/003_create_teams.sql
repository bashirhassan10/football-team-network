CREATE TABLE IF NOT EXISTS teams (
    id SERIAL PRIMARY KEY,

    team_name VARCHAR NOT NULL,
    category VARCHAR NOT NULL,
    contact_name VARCHAR NOT NULL,
    phone VARCHAR NOT NULL,
    pitch_address TEXT NOT NULL,

    verification_status VARCHAR NOT NULL DEFAULT 'UNVERIFIED',
    created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,

    state_id INTEGER,
    lga_id INTEGER,

    approved_at TIMESTAMP,
    expiry_date TIMESTAMP,

    rejection_reason TEXT,
    rejected_at TIMESTAMP,
    resubmit_deadline TIMESTAMP,

    email VARCHAR,
    password_hash TEXT,

    CONSTRAINT teams_state_id_fkey
        FOREIGN KEY (state_id)
        REFERENCES states(id),

    CONSTRAINT teams_lga_id_fkey
        FOREIGN KEY (lga_id)
        REFERENCES lgas(id)
);
