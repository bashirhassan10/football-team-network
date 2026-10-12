CREATE TABLE IF NOT EXISTS squad_players (
 id BIGSERIAL PRIMARY KEY,
 team_id INTEGER NOT NULL REFERENCES teams(id) ON DELETE CASCADE,
 full_name VARCHAR(120) NOT NULL,
 jersey_number INTEGER NOT NULL CHECK (jersey_number BETWEEN 1 AND 99),
 position VARCHAR(20) NOT NULL CHECK (position IN ('Goalkeeper','Defender','Midfielder','Forward')),
 is_captain BOOLEAN NOT NULL DEFAULT FALSE,
 created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
 UNIQUE(team_id, jersey_number)
);
CREATE UNIQUE INDEX IF NOT EXISTS squad_one_captain_per_team ON squad_players(team_id) WHERE is_captain;
CREATE INDEX IF NOT EXISTS squad_players_team_idx ON squad_players(team_id);
