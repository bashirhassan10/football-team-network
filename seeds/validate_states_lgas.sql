-- Validate nationwide Nigeria location seed integrity.
-- Run after seeds/001_states_lgas.sql.
-- Expected national coverage: 36 states + FCT = 37 top-level locations, 774 LGAs/area councils.

DO $$
DECLARE
    state_count INTEGER;
    lga_count INTEGER;
    duplicate_pairs INTEGER;
    orphan_lgas INTEGER;
BEGIN
    SELECT COUNT(*) INTO state_count FROM states;
    SELECT COUNT(*) INTO lga_count FROM lgas;

    SELECT COUNT(*) INTO duplicate_pairs
    FROM (
        SELECT name, state_id
        FROM lgas
        GROUP BY name, state_id
        HAVING COUNT(*) > 1
    ) duplicates;

    SELECT COUNT(*) INTO orphan_lgas
    FROM lgas l
    LEFT JOIN states s ON s.id = l.state_id
    WHERE s.id IS NULL;

    IF state_count <> 37 THEN
        RAISE EXCEPTION 'location seed validation failed: expected 37 states/FCT, got %', state_count;
    END IF;

    IF lga_count <> 774 THEN
        RAISE EXCEPTION 'location seed validation failed: expected 774 LGAs/area councils, got %', lga_count;
    END IF;

    IF duplicate_pairs <> 0 THEN
        RAISE EXCEPTION 'location seed validation failed: found % duplicate LGA/state pairs', duplicate_pairs;
    END IF;

    IF orphan_lgas <> 0 THEN
        RAISE EXCEPTION 'location seed validation failed: found % LGAs without a valid state/FCT', orphan_lgas;
    END IF;

    RAISE NOTICE 'location seed validation passed: % states/FCT, % LGAs/area councils', state_count, lga_count;
END $$;
