CREATE TABLE IF NOT EXISTS payments (
    id SERIAL PRIMARY KEY,

    team_id INTEGER NOT NULL,
    amount INTEGER NOT NULL,
    currency VARCHAR NOT NULL DEFAULT 'NGN',
    payment_reference VARCHAR NOT NULL UNIQUE,
    status VARCHAR NOT NULL DEFAULT 'PENDING',

    paid_at TIMESTAMP,
    created_at TIMESTAMP NOT NULL DEFAULT NOW(),

    CONSTRAINT payments_team_id_fkey
        FOREIGN KEY (team_id)
        REFERENCES teams(id)
);
