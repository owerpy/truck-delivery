#!/bin/bash
# Ночная копия базы Karvon. Ставится на сервер в ~/karvon-backup и запускается из cron.
# Хранит 14 последних ночей и первое число каждого месяца за полгода.
# Копию сразу перечитываем целиком; если что-то не так – бот пишет владельцу панели.
set -uo pipefail
umask 077
DIR="${BACKUP_DIR:-$HOME/karvon-backup}"
ENV_FILE="${ENV_FILE:-/opt/truck-delivery/.env}"
DB_BOX="${DB_BOX:-truck_postgres}"
MIN_BYTES="${MIN_BYTES:-50000}"
mkdir -p "$DIR/daily" "$DIR/monthly"
exec 9>"$DIR/.lock"; flock -n 9 || exit 0

sql() { docker exec "$DB_BOX" sh -c 'psql -U "$POSTGRES_USER" -d "$POSTGRES_DB" -At -c "$0"' "$1"; }

# Кому писать о сбое. Список держим рядом: когда база лежит, спросить её уже нельзя.
owners() { sql "SELECT DISTINCT t.telegram_id FROM staff_telegram t JOIN admin_staff s USING (user_id) WHERE s.staff_role = 'owner' AND t.last_login_at IS NOT NULL"; }
ids=$(owners 2>/dev/null) && [ -n "$ids" ] && echo "$ids" > "$DIR/.owners"

fail() {
  echo "$(date '+%F %T') ОШИБКА: $1" >> "$DIR/backup.log"
  rm -f "$DIR/daily/.new.dump"
  local token; token=$(grep -m1 '^TELEGRAM_BOT_TOKEN=' "$ENV_FILE" | cut -d= -f2- | tr -d "\"'")
  [ -n "$token" ] || exit 1
  for id in $(cat "$DIR/.owners" 2>/dev/null); do
    # адрес с токеном идёт через stdin: в списке процессов его не видно
    printf 'url = "%s/bot%s/sendMessage"\n' "${TG_API:-https://api.telegram.org}" "$token" |
      curl -s -m 20 -o /dev/null -K - --data-urlencode "chat_id=$id" --data-urlencode "text=⚠️ Karvon: ночная копия базы не сделана. Причина: $1"
  done
  exit 1
}

NEW="$DIR/daily/.new.dump"
docker exec "$DB_BOX" sh -c 'pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" -Fc --no-owner' > "$NEW" 2> "$DIR/last-error.txt" || fail "база не отдала данные"
size=$(stat -c %s "$NEW")
[ "$size" -ge "$MIN_BYTES" ] || fail "копия подозрительно маленькая ($size байт)"
# разбираем архив до последней строки: обрезанный или битый здесь не пройдёт
docker exec -i "$DB_BOX" pg_restore -f /dev/null < "$NEW" 2>> "$DIR/last-error.txt" || fail "копия не читается"

mv "$NEW" "$DIR/daily/karvon-$(date +%F).dump"
[ "$(date +%d)" = "01" ] && cp "$DIR/daily/karvon-$(date +%F).dump" "$DIR/monthly/"
ls -1 "$DIR"/daily/karvon-*.dump 2>/dev/null | sort -r | tail -n +15 | xargs -r rm -f
ls -1 "$DIR"/monthly/karvon-*.dump 2>/dev/null | sort -r | tail -n +7 | xargs -r rm -f
echo "$(date '+%F %T') готово, $size байт" >> "$DIR/backup.log"
tail -n 400 "$DIR/backup.log" > "$DIR/.log" && mv "$DIR/.log" "$DIR/backup.log"
