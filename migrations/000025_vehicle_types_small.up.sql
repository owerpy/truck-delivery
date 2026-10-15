-- Малотоннажные машины и Чакман появились в приложении и в мини-аппе,
-- но в enum базы их не было: водитель выбирал «Лабо» или «Газель» и получал
-- ошибку при регистрации (invalid input value for enum vehicle_type).
--
-- ALTER TYPE ... ADD VALUE нельзя откатить, поэтому down пустой.
-- В PostgreSQL 12+ это допустимо внутри транзакции, пока новое значение
-- не используется в той же транзакции — здесь мы только добавляем.
ALTER TYPE vehicle_type ADD VALUE IF NOT EXISTS 'shacman' AFTER 'flatbed';
ALTER TYPE vehicle_type ADD VALUE IF NOT EXISTS 'labo' AFTER 'shacman';
ALTER TYPE vehicle_type ADD VALUE IF NOT EXISTS 'gazelle' AFTER 'labo';
ALTER TYPE vehicle_type ADD VALUE IF NOT EXISTS 'isuzu_5' AFTER 'gazelle';
ALTER TYPE vehicle_type ADD VALUE IF NOT EXISTS 'isuzu_10' AFTER 'isuzu_5';
