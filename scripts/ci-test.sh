#!/usr/bin/env bash
# Все проверки сервера: go vet, юнит-тесты, тесты на настоящей базе и сквозные
# тесты на запущенном сервере. Гоняется в GitHub перед каждой выкаткой: если
# что-то упало, на рабочий сервер ничего не уходит.
#   TEST_DATABASE_URL – пустая база с накатанными миграциями. Не рабочая!
set -euo pipefail
cd "$(dirname "$0")/.."
: "${TEST_DATABASE_URL:?нужна тестовая база}"
case "$TEST_DATABASE_URL" in
  *@127.0.0.1:*|*@localhost:*) ;;
  *) echo "Тесты стирают таблицы – только локальная база"; exit 1 ;;
esac
export TEST_DATABASE_URL GOFLAGS=-count=1

echo "== go vet"; go vet ./...
echo "== юнит-тесты"; go test ./...
echo "== тесты на базе"; go test -tags integration ./internal/repository/postgres/

echo "== сквозные тесты"
port=${CI_PORT:-18180}
tmp=$(mktemp -d); pid=""
trap '[ -z "$pid" ] || kill "$pid" 2>/dev/null || true; rm -rf "$tmp"' EXIT
rest=${TEST_DATABASE_URL#*://}; auth=${rest%%@*}; host=${rest#*@}; name=${host#*/}; host=${host%%/*}
go build -o "$tmp/api" ./cmd/api
secret=ci-secret-for-tests-only-0123456789-0123456789

# start [ИМЯ=значение…] – перезапускает сервер с добавленными настройками
start() {
  if [ -n "$pid" ]; then kill "$pid"; wait "$pid" 2>/dev/null || true; fi
  env APP_ENV=development APP_PORT="$port" JWT_SECRET=$secret \
    POSTGRES_HOST="${host%%:*}" POSTGRES_PORT="${host##*:}" POSTGRES_DB="${name%%\?*}" \
    POSTGRES_USER="${auth%%:*}" POSTGRES_PASSWORD="${auth#*:}" POSTGRES_SSLMODE=disable \
    TELEGRAM_BOT_TOKEN=e2e TELEGRAM_API_BASE=http://127.0.0.1:18999 \
    TG_WEBAPP_URL=https://tma.example/app BOARD_ALERTS_TICK_SEC=2 RESERVATION_TICK_SEC=2 \
    REVIEW_LOGINS="998900000110:246813,998900000111:246813" "$@" \
    "$tmp/api" >> "$tmp/api.log" 2>&1 &
  pid=$!
  for _ in $(seq 60); do
    kill -0 "$pid" 2>/dev/null || break
    curl -sf "http://127.0.0.1:$port/health" >/dev/null && return 0
    sleep 0.5
  done
  echo "сервер не поднялся"; tail -40 "$tmp/api.log"; exit 1
}
start

e2e() {
  E2E_BASE="http://127.0.0.1:$port/api/v1" E2E_JWT_SECRET=$secret \
  E2E_REVIEW_PHONE="+9989000001$1" E2E_REVIEW_CODE=246813 E2E_SMS_OFF="${2:-}" \
  go test -run "${3:-.}" -v -tags e2e ./e2e/ > "$tmp/e2e.log" 2>&1
}
# check НОМЕР ЗАПАСНОЙ [SMS_OFF] [ТЕСТ]
# Сквозные тесты ждут фоновые проверки сервера, и на занятой машине могут не
# успеть, поэтому одна повторная попытка.
check() {
  if ! e2e "$1" "${3:-}" "${4:-}"; then
    grep -E "^\s*(--- FAIL|.*_test.go:)" "$tmp/e2e.log" | head -20 || true
    echo "-- повтор"
    e2e "$2" "${3:-}" "${4:-}" || { grep -vE "^(=== |--- PASS)" "$tmp/e2e.log" | tail -60; echo "-- журнал сервера"; tail -30 "$tmp/api.log"; exit 1; }
  fi
  grep -E "^(--- |ok)" "$tmp/e2e.log"
}
check 10 11

echo "== вход, когда SMS не работают"
start SMS_PROVIDER=off TELEGRAM_BOT_USERNAME=e2e_bot
check 10 11 1 TestOTPTelegramWhenSMSDown
echo "Все проверки прошли"
