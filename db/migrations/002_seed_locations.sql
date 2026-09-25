-- 002_seed_locations.sql
-- Re-runnable starter dataset: 36 states + FCT, and all 23 Benue LGAs.
-- Other states need a reviewed, licensed LGA dataset before nationwide registration.
BEGIN;

INSERT INTO states (name) VALUES
    ('Abia'),
    ('Adamawa'),
    ('Akwa Ibom'),
    ('Anambra'),
    ('Bauchi'),
    ('Bayelsa'),
    ('Benue'),
    ('Borno'),
    ('Cross River'),
    ('Delta'),
    ('Ebonyi'),
    ('Edo'),
    ('Ekiti'),
    ('Enugu'),
    ('Federal Capital Territory'),
    ('Gombe'),
    ('Imo'),
    ('Jigawa'),
    ('Kaduna'),
    ('Kano'),
    ('Katsina'),
    ('Kebbi'),
    ('Kogi'),
    ('Kwara'),
    ('Lagos'),
    ('Nasarawa'),
    ('Niger'),
    ('Ogun'),
    ('Ondo'),
    ('Osun'),
    ('Oyo'),
    ('Plateau'),
    ('Rivers'),
    ('Sokoto'),
    ('Taraba'),
    ('Yobe'),
    ('Zamfara')
ON CONFLICT (name) DO NOTHING;

INSERT INTO lgas (state_id, name)
SELECT s.id, v.name
FROM states AS s
CROSS JOIN (VALUES
    ('Ado'),
    ('Agatu'),
    ('Apa'),
    ('Buruku'),
    ('Gboko'),
    ('Guma'),
    ('Gwer East'),
    ('Gwer West'),
    ('Katsina-Ala'),
    ('Konshisha'),
    ('Kwande'),
    ('Logo'),
    ('Makurdi'),
    ('Obi'),
    ('Ogbadibo'),
    ('Ohimini'),
    ('Oju'),
    ('Okpokwu'),
    ('Otukpo'),
    ('Tarka'),
    ('Ukum'),
    ('Ushongo'),
    ('Vandeikya')
) AS v(name)
WHERE s.name = 'Benue'
ON CONFLICT (state_id, name) DO NOTHING;

COMMIT;
