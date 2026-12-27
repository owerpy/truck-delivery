-- Слова, по которым узнаём кузов в объявлениях из Telegram. Свои слова, если их уже вписали в панели, не трогаем.
UPDATE vehicle_types SET words = 'лабо, labo, дамас, damas' WHERE code = 'labo' AND words = '';
UPDATE vehicle_types SET words = 'газель, газел, gazel' WHERE code = 'gazelle' AND words = '';
UPDATE vehicle_types SET words = 'чакман, шакман, chakman, shakman, shacman' WHERE code = 'shacman' AND words = '';
UPDATE vehicle_types SET words = 'шаланда, shalanda, борт, bort' WHERE code = 'open' AND words = '';
UPDATE vehicle_types SET words = 'тент, tent' WHERE code = 'closed' AND words = '';
UPDATE vehicle_types SET words = 'реф, ref, холодильник' WHERE code = 'refrigerator' AND words = '';
UPDATE vehicle_types SET words = 'площадка, ploshadka, платформа, platforma' WHERE code = 'flatbed' AND words = '';
UPDATE vehicle_types SET words = 'цистерна, sisterna, tsisterna, бензовоз, benzovoz' WHERE code = 'tank' AND words = '';
