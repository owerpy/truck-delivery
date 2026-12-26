-- Список машин теперь в базе и меняется из админки: новая машина появляется
-- в приложении и мини-аппе без релиза. Поэтому тип кузова — текст, а не enum.
ALTER TABLE vehicles ALTER COLUMN type TYPE TEXT USING type::text;
ALTER TABLE orders   ALTER COLUMN vehicle_type_req TYPE TEXT USING vehicle_type_req::text;
ALTER TABLE tariffs  ALTER COLUMN vehicle_type TYPE TEXT USING vehicle_type::text;

CREATE TABLE IF NOT EXISTS vehicle_types (
    code        TEXT PRIMARY KEY,
    name_ru     TEXT NOT NULL,
    name_uz     TEXT NOT NULL,
    name_en     TEXT NOT NULL DEFAULT '',
    capacity_kg DOUBLE PRECISION NOT NULL,
    base_uzs    DOUBLE PRECISION NOT NULL,
    per_km_uzs  DOUBLE PRECISION NOT NULL,
    icon        TEXT NOT NULL,
    by_weight   BOOLEAN NOT NULL DEFAULT FALSE, -- предлагать самой по весу груза
    exact_only  BOOLEAN NOT NULL DEFAULT FALSE, -- заявку может взять только такая машина
    words       TEXT NOT NULL DEFAULT '',       -- как её пишут в объявлениях, через запятую
    hidden      BOOLEAN NOT NULL DEFAULT FALSE,
    sort_order  INT NOT NULL DEFAULT 0,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO vehicle_types (code, name_ru, name_uz, name_en, capacity_kg, base_uzs, per_km_uzs, icon, by_weight, exact_only, words, sort_order) VALUES
('labo', 'Лабо / Дамас', 'Labo / Damas', 'Labo / Damas', 700, 100000, 2500, 'labo', TRUE, FALSE, '', 1),
('gazelle', 'Газель (фургон)', 'Gazel (furgon)', 'Gazelle (van)', 1500, 250000, 4000, 'gazelle', TRUE, FALSE, '', 2),
('isuzu_5', 'Исузу 3-5 т', 'Isuzu 3-5 t', 'Isuzu 3-5 t', 5000, 500000, 6500, 'isuzu_5', TRUE, FALSE, '', 3),
('ref_5', 'Малый рефрижератор', 'Kichik refrijerator', 'Small reefer', 5000, 700000, 8500, 'ref_small', FALSE, TRUE, 'исузу реф, isuzu ref', 4),
('isuzu_10', 'Исузу 10 т', 'Isuzu 10 t', 'Isuzu 10 t', 10000, 900000, 9000, 'isuzu_10', TRUE, FALSE, '', 5),
('kamaz', 'Камаз', 'Kamaz', 'Kamaz', 15000, 1100000, 10500, 'kamaz', FALSE, FALSE, 'камаз, kamaz', 6),
('shacman', 'Чакман', 'Chakman', 'Shacman', 25000, 1300000, 12000, 'shacman', FALSE, FALSE, '', 7),
('samosval', 'Самосвал', 'Samosval', 'Dump truck', 25000, 1500000, 13000, 'dump', FALSE, TRUE, 'самосвал, samosval', 8),
('open', 'Бортовая шаланда', 'Bortli shalanda', 'Flatbed truck', 25000, 1700000, 14000, 'open', FALSE, FALSE, '', 9),
('closed', 'Фура (тент)', 'Fura (tentli)', 'Tented truck', 25000, 1700000, 14000, 'closed', TRUE, FALSE, '', 10),
('mega', 'Мега-фура', 'Mega fura', 'Mega trailer', 25000, 1900000, 15500, 'mega', FALSE, FALSE, 'мега фура, мега-фура, мегафура, mega fura, юмбо, jumbo, yumbo', 11),
('refrigerator', 'Рефрижератор', 'Refrijerator', 'Refrigerator', 22000, 2100000, 17000, 'refrigerator', FALSE, TRUE, '', 12),
('container', 'Контейнеровоз', 'Konteyner tashuvchi', 'Container truck', 25000, 1800000, 14500, 'container', FALSE, TRUE, 'контейнеровоз, konteynerovoz', 13),
('flatbed', 'Площадка', 'Maydoncha', 'Platform', 25000, 2100000, 16000, 'flatbed', FALSE, FALSE, '', 14),
('tank', 'Цистерна', 'Sisterna', 'Tanker', 25000, 2100000, 16000, 'tank', FALSE, TRUE, '', 15),
('tral', 'Трал', 'Tral', 'Lowboy', 40000, 3000000, 22000, 'lowboy', FALSE, TRUE, 'трал, низкорамник, tral', 16)
ON CONFLICT (code) DO NOTHING;
