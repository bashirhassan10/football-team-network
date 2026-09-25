CREATE TABLE IF NOT EXISTS lgas (
    id SERIAL PRIMARY KEY,
    name VARCHAR NOT NULL,
    state_id INTEGER NOT NULL,
    CONSTRAINT fk_lgas_state
        FOREIGN KEY (state_id)
        REFERENCES states(id)
        ON DELETE CASCADE,
    CONSTRAINT unique_lga_per_state
        UNIQUE (name, state_id)
);
