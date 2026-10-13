-- Optional pitch coordinates; existing teams remain valid without GPS data.
ALTER TABLE teams
    ADD COLUMN IF NOT EXISTS pitch_name TEXT,
    ADD COLUMN IF NOT EXISTS pitch_latitude DOUBLE PRECISION,
    ADD COLUMN IF NOT EXISTS pitch_longitude DOUBLE PRECISION;

-- Coordinates must be provided together and be within valid geographic bounds.
ALTER TABLE teams
    ADD CONSTRAINT teams_pitch_coordinates_pair_check
    CHECK ((pitch_latitude IS NULL) = (pitch_longitude IS NULL)),
    ADD CONSTRAINT teams_pitch_latitude_range_check
    CHECK (pitch_latitude IS NULL OR (isfinite(pitch_latitude) AND pitch_latitude BETWEEN -90 AND 90)),
    ADD CONSTRAINT teams_pitch_longitude_range_check
    CHECK (pitch_longitude IS NULL OR (isfinite(pitch_longitude) AND pitch_longitude BETWEEN -180 AND 180));
