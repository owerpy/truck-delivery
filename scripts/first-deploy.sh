#!/bin/bash
# Запускается на сервере (VM 100) ОДИН РАЗ для первого запуска
# Выполнять как: sudo -u deploy bash first-deploy.sh
set -e

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
log()  { echo -e "${GREEN}[✓]${NC} $1"; }
warn() { echo -e "${YELLOW}[!]${NC} $1"; }
err()  { echo -e "${RED}[✗]${NC} $1"; exit 1; }

cd /opt/truck-delivery

# Проверяем .env
[ ! -f .env ] && err ".env not found! Copy from .env.example and fill in values"

source .env
[ -z "$POSTGRES_PASSWORD" ] && err "Fill POSTGRES_PASSWORD in .env"
[ -z "$JWT_SECRET"         ] && err "Fill JWT_SECRET in .env"
[ -z "$DOMAIN"             ] && err "Fill DOMAIN in .env"

log "Starting PostgreSQL..."
docker compose up -d postgres
sleep 8

log "Starting Backend..."
docker compose up -d backend
sleep 5

# Health check
if curl -sf http://localhost:8080/health > /dev/null; then
    log "Backend is healthy!"
else
    warn "Backend not responding yet, checking logs..."
    docker compose logs --tail=30 backend
fi

# SSL Setup
log "Setting up SSL for domain: $DOMAIN"
warn "Make sure DNS A record points to this server IP!"
echo ""
read -p "Press Enter when DNS is ready, or Ctrl+C to skip SSL for now..."

# Temp nginx без SSL для certbot challenge
cat > /opt/truck-delivery/nginx/conf.d/temp.conf << NGINX
server {
    listen 80;
    location /.well-known/acme-challenge/ { root /var/www/certbot; }
    location / { proxy_pass http://backend:8080; }
}
NGINX

docker compose up -d nginx

# Get SSL cert
docker run --rm \
    -v /opt/truck-delivery/certbot_conf:/etc/letsencrypt \
    -v /opt/truck-delivery/certbot_www:/var/www/certbot \
    certbot/certbot certonly \
    --webroot --webroot-path=/var/www/certbot \
    --email admin@$DOMAIN \
    --agree-tos --no-eff-email \
    -d $DOMAIN

# Replace nginx config with SSL version
sed "s/DOMAIN_PLACEHOLDER/$DOMAIN/g" nginx/conf.d/truck.conf > nginx/conf.d/truck_ssl.conf
rm nginx/conf.d/temp.conf

docker compose restart nginx

echo ""
echo "════════════════════════════════════════"
echo "🎉 Deployment complete!"
echo ""
echo "🌐 API:     https://$DOMAIN/api/v1"
echo "📖 Swagger: https://$DOMAIN/swagger/index.html"
echo "💚 Health:  https://$DOMAIN/health"
echo ""
echo "📱 Update Flutter app:"
echo "   static const String _host = '$DOMAIN';"
echo "   static const String baseUrl = 'https://\$_host';"
echo "   static const String wsUrl   = 'wss://\$_host';"
echo "════════════════════════════════════════"
