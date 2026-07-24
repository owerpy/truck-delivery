# Telegram Mini App — деплой (фронт встроен в бэкенд)

Мини-апп лежит в webapp/dist и ВСТРОЕН в бинарник (go:embed).
Деплой фронта = обычный деплой бэкенда: git push → Actions → docker pull.
Бэкенд сам отдаёт мини-апп по адресу /tma/ и метаданные по /api/v1/meta.

## ⚠️ Обязательное условие — ДОМЕН + HTTPS
Telegram открывает Mini App только по HTTPS. Нужен домен на 88.99.216.155
и сертификат (certbot-контейнер уже в compose, профиль ssl).
Пример ниже: td.example.uz — замени на свой.

## 1. Бот в BotFather
1. @BotFather → /newbot → имя «Truck Delivery» → username, напр. TruckDeliveryUzBot.
2. В /opt/truck-delivery/.env добавь:
   TELEGRAM_BOT_TOKEN=123456:AA...
   TELEGRAM_BOT_USERNAME=TruckDeliveryUzBot
   TG_WEBAPP_URL=https://td.example.uz/tma/
3. В docker-compose.yml в environment сервиса backend добавь две строки:
   TELEGRAM_BOT_USERNAME: ${TELEGRAM_BOT_USERNAME:-}
   TG_WEBAPP_URL:         ${TG_WEBAPP_URL:-}
   (TELEGRAM_BOT_TOKEN там уже есть)
4. BotFather → /mybots → бот → Bot Settings → Menu Button →
   URL: https://td.example.uz/tma/

## 2. Миграция 000018 (если ещё не применена)
sudo docker cp migrations/000018_telegram.up.sql truck_postgres:/tmp/m.sql
sudo docker exec -it truck_postgres psql -U truck -d truck_delivery -f /tmp/m.sql
sudo docker exec -it truck_postgres psql -U truck -d truck_delivery -c "UPDATE schema_migrations SET version=18, dirty=false;"

## 3. Nginx (HTTPS): всё проксируем на backend
server 443 (с сертификатом) — минимум два location:
    location /tma/    { proxy_pass http://backend:8080; proxy_set_header Host $host; }
    location /api/v1/ { proxy_pass http://backend:8080; proxy_set_header Host $host; }
(или просто location / { proxy_pass http://backend:8080; } — бэкенд отдаст и API, и /tma)

## 4. Выкат
Обычный: распаковать этот архив в бэкенд-репо → git push → зелёный Actions →
sudo docker compose pull backend && sudo docker compose up -d --force-recreate backend

## 5. Проверка
1. Логи: "telegram bot started".
2. https://td.example.uz/tma/ открывается в браузере (до HTTPS можно смоук:
   http://88.99.216.155:8080/tma/ — интерфейс покажется, но в Telegram без HTTPS не заработает).
3. Бот: /start → «📱 Поделиться номером» → «Номер получен ✅».
4. Кнопка меню бота → мини-апп → роль → заявки.
5. Водитель: при открытой мини-аппе точки идут сами; для фона — Live Location боту на 8 ч.

## Обновление фронта в будущем
Исходники — truck-delivery-tma.zip. После правок:
  npm install && npm run build
  скопировать dist/ в webapp/dist бэкенд-репо → git push.
Имя бота фронт берёт с бэкенда (/api/v1/meta) — пересборка под username не нужна.
