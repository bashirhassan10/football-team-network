-- Seed Kano and Jigawa states
INSERT INTO states (name)
VALUES ('Kano'), ('Jigawa')
ON CONFLICT (name) DO NOTHING;

-- Kano LGAs
INSERT INTO lgas (name, state_id)
SELECT lga.name, s.id
FROM states s
CROSS JOIN (
    VALUES
        ('Ajingi'),
        ('Albasu'),
        ('Bagwai'),
        ('Bebeji'),
        ('Bichi'),
        ('Bunkure'),
        ('Dala'),
        ('Dambatta'),
        ('Dawakin Kudu'),
        ('Dawakin Tofa'),
        ('Doguwa'),
        ('Fagge'),
        ('Gabasawa'),
        ('Garko'),
        ('Garun Mallam'),
        ('Gaya'),
        ('Gezawa'),
        ('Gwale'),
        ('Gwarzo'),
        ('Kabo'),
        ('Kano Municipal'),
        ('Karaye'),
        ('Kibiya'),
        ('Kiru'),
        ('Kumbotso'),
        ('Kunchi'),
        ('Kura'),
        ('Madobi'),
        ('Makoda'),
        ('Minjibir'),
        ('Nassarawa'),
        ('Rano'),
        ('Rimin Gado'),
        ('Rogo'),
        ('Shanono'),
        ('Sumaila'),
        ('Takai'),
        ('Tarauni'),
        ('Tofa'),
        ('Tsanyawa'),
        ('Tudun Wada'),
        ('Ungogo'),
        ('Warawa'),
        ('Wudil')
) AS lga(name)
WHERE s.name = 'Kano'
ON CONFLICT (name, state_id) DO NOTHING;

-- Jigawa LGAs
INSERT INTO lgas (name, state_id)
SELECT lga.name, s.id
FROM states s
CROSS JOIN (
    VALUES
        ('Auyo'),
        ('Babura'),
        ('Biriniwa'),
        ('Birnin Kudu'),
        ('Buji'),
        ('Dutse'),
        ('Gagarawa'),
        ('Garki'),
        ('Gumel'),
        ('Guri'),
        ('Gwaram'),
        ('Gwiwa'),
        ('Hadejia'),
        ('Jahun'),
        ('Kaugama'),
        ('Kafin Hausa'),
        ('Kazaure'),
        ('Kiri Kasamma'),
        ('Kiyawa'),
        ('Maigatari'),
        ('Mallam Madori'),
        ('Miga'),
        ('Ringim'),
        ('Roni'),
        ('Sule Tankarkar'),
        ('Taura'),
        ('Yankwashi')
) AS lga(name)
WHERE s.name = 'Jigawa'
ON CONFLICT (name, state_id) DO NOTHING;
