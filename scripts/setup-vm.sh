#!/bin/bash
# Запускается ОДИН РАЗ на VM 100 (truck) после Ubuntu установки
# ssh ubuntu@10.10.10.20 "bash -s" < setup-vm.sh
set -e

RED='\033[0;31m'; GREEN='\033[0;32m'; YELLOW='\033[1;33m'; NC='\033[0m'
log()  { echo -e "${GREEN}[✓]${NC} $1"; }
warn() { echo -e "${YELLOW}[!]${NC} $1"; }

echo "🚛 Setting up Truck Delivery VM"
echo "================================"

# ─── System ───────────────────────────────────────────────────────────────────
log "Updating system..."
apt-get update -qq && apt-get upgrade -y -qq

# ─── Docker ───────────────────────────────────────────────────────────────────
if ! command -v docker &>/dev/null; then
    log "Installing Docker..."
    curl -fsSL https://get.docker.com | sh
    systemctl enable --now docker
else
    log "Docker already installed"
fi

# ─── Docker Compose ───────────────────────────────────────────────────────────
if ! docker compose version &>/dev/null; then
    log "Installing Docker Compose plugin..."
    apt-get install -y docker-compose-plugin
fi

# ─── Add current user to docker group ────────────────────────────────────────
usermod -aG docker $SUDO_USER 2>/dev/null || true

# ─── Create deploy user ───────────────────────────────────────────────────────
if ! id "deploy" &>/dev/null; then
    log "Creating deploy user..."
    useradd -m -s /bin/bash deploy
    usermod -aG docker deploy
fi

# ─── App directory ────────────────────────────────────────────────────────────
log "Creating app directory..."
mkdir -p /opt/truck-delivery/{nginx/conf.d,scripts,logs}
chown -R deploy:deploy /opt/truck-delivery

# ─── SSH key for GitHub Actions ───────────────────────────────────────────────
log "Setting up SSH for CI/CD..."
mkdir -p /home/deploy/.ssh
chmod 700 /home/deploy/.ssh

# Generate deploy key
if [ ! -f /home/deploy/.ssh/id_ed25519 ]; then
    ssh-keygen -t ed25519 -C "deploy@truck-delivery" -f /home/deploy/.ssh/id_ed25519 -N ""
    chown -R deploy:deploy /home/deploy/.ssh
fi

echo ""
echo "════════════════════════════════════════"
echo "✅ VM setup complete!"
echo ""
echo "📋 Next steps:"
echo ""
echo "1. Add this SSH public key to GitHub Secrets as SERVER_SSH_KEY:"
echo ""
cat /home/deploy/.ssh/id_ed25519
echo ""
echo "2. Add deploy public key to authorized_keys:"
echo ""
cat /home/deploy/.ssh/id_ed25519.pub >> /home/deploy/.ssh/authorized_keys
echo ""
echo "3. Set GitHub Secrets:"
echo "   SERVER_HOST = 88.99.216.155  (Hetzner IP)"
echo "   SERVER_USER = deploy"
echo "   SERVER_PORT = 22"
echo "   SERVER_SSH_KEY = (private key above)"
echo ""
echo "4. Upload docker-compose.yml and .env to /opt/truck-delivery/"
echo ""
echo "════════════════════════════════════════"
