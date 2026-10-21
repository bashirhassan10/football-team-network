-- Optional match-specific venue GPS. Existing requests remain valid without coordinates.
ALTER TABLE match_requests
  ADD COLUMN IF NOT EXISTS venue_latitude DOUBLE PRECISION,
  ADD COLUMN IF NOT EXISTS venue_longitude DOUBLE PRECISION;

ALTER TABLE match_requests
  ADD CONSTRAINT match_venue_coordinates_pair_check
  CHECK ((venue_latitude IS NULL) = (venue_longitude IS NULL)),
  ADD CONSTRAINT match_venue_latitude_range_check
  CHECK (venue_latitude IS NULL OR venue_latitude BETWEEN -90 AND 90),
  ADD CONSTRAINT match_venue_longitude_range_check
  CHECK (venue_longitude IS NULL OR venue_longitude BETWEEN -180 AND 180);
