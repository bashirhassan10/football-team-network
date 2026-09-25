-- 003_seed_kano_jigawa_lgas.sql
-- Re-runnable: 44 Kano LGAs and 27 Jigawa LGAs (Dutse is in Jigawa).
-- Sources checked 2026-09-25:
-- https://kanostate.gov.ng/lgas/
-- https://kanostate.gov.ng/ova_doc/all-44-kano-state-lgas-2025-budgets/
-- https://jigawastate.gov.ng/jglga
BEGIN;

INSERT INTO lgas (state_id, name)
SELECT s.id, v.lga_name
FROM (VALUES
    ('Kano', 'Ajingi'),
    ('Kano', 'Albasu'),
    ('Kano', 'Bagwai'),
    ('Kano', 'Bebeji'),
    ('Kano', 'Bichi'),
    ('Kano', 'Bunkure'),
    ('Kano', 'Dala'),
    ('Kano', 'Dambatta'),
    ('Kano', 'Dawakin Kudu'),
    ('Kano', 'Dawakin Tofa'),
    ('Kano', 'Doguwa'),
    ('Kano', 'Fagge'),
    ('Kano', 'Gabasawa'),
    ('Kano', 'Garko'),
    ('Kano', 'Garun Mallam'),
    ('Kano', 'Gaya'),
    ('Kano', 'Gezawa'),
    ('Kano', 'Gwale'),
    ('Kano', 'Gwarzo'),
    ('Kano', 'Kabo'),
    ('Kano', 'Kano Municipal'),
    ('Kano', 'Karaye'),
    ('Kano', 'Kibiya'),
    ('Kano', 'Kiru'),
    ('Kano', 'Kumbotso'),
    ('Kano', 'Kunchi'),
    ('Kano', 'Kura'),
    ('Kano', 'Madobi'),
    ('Kano', 'Makoda'),
    ('Kano', 'Minjibir'),
    ('Kano', 'Nassarawa'),
    ('Kano', 'Rano'),
    ('Kano', 'Rimin Gado'),
    ('Kano', 'Roggo'),
    ('Kano', 'Shanono'),
    ('Kano', 'Sumaila'),
    ('Kano', 'Takai'),
    ('Kano', 'Tarauni'),
    ('Kano', 'Tofa'),
    ('Kano', 'Tsanyawa'),
    ('Kano', 'Tudun Wada'),
    ('Kano', 'Ungogo'),
    ('Kano', 'Warawa'),
    ('Kano', 'Wudil'),
    ('Jigawa', 'Auyo'),
    ('Jigawa', 'Babura'),
    ('Jigawa', 'Biriniwa'),
    ('Jigawa', 'Birnin Kudu'),
    ('Jigawa', 'Buji'),
    ('Jigawa', 'Dutse'),
    ('Jigawa', 'Gagarawa'),
    ('Jigawa', 'Garki'),
    ('Jigawa', 'Gumel'),
    ('Jigawa', 'Guri'),
    ('Jigawa', 'Gwaram'),
    ('Jigawa', 'Gwiwa'),
    ('Jigawa', 'Hadejia'),
    ('Jigawa', 'Jahun'),
    ('Jigawa', 'Kafin Hausa'),
    ('Jigawa', 'Kaugama'),
    ('Jigawa', 'Kazaure'),
    ('Jigawa', 'Kiri Kasamma'),
    ('Jigawa', 'Kiyawa'),
    ('Jigawa', 'Maigatari'),
    ('Jigawa', 'Mallam Madori'),
    ('Jigawa', 'Miga'),
    ('Jigawa', 'Ringim'),
    ('Jigawa', 'Roni'),
    ('Jigawa', 'Sule Tankarkar'),
    ('Jigawa', 'Taura'),
    ('Jigawa', 'Yankwashi')
) AS v(state_name, lga_name)
JOIN states AS s ON s.name = v.state_name
ON CONFLICT (state_id, name) DO NOTHING;

COMMIT;
