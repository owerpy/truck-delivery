-- В каналах одно и то же объявление публикуют по многу раз (репосты,
-- перепубликации). Храним только уникальные тексты — это резко сокращает
-- и объём доски, и расход ИИ на разбор.

-- Сначала убираем уже накопившиеся дубли (оставляем самую свежую запись).
DELETE FROM board_ads a
USING board_ads b
WHERE md5(a.original_text) = md5(b.original_text)
  AND a.created_at < b.created_at;

CREATE UNIQUE INDEX IF NOT EXISTS uq_board_ads_texthash
    ON board_ads (md5(original_text));
