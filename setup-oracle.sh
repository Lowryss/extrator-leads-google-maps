#!/bin/bash
# Script de instalação automática — Oracle Cloud Free Tier (Ubuntu 22.04)
# Execute com: bash setup-oracle.sh

set -e

echo "=== [1/5] Atualizando sistema ==="
sudo apt-get update -y
sudo apt-get upgrade -y

echo "=== [2/5] Instalando Docker ==="
sudo apt-get install -y ca-certificates curl gnupg
sudo install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/ubuntu/gpg | sudo gpg --dearmor -o /etc/apt/keyrings/docker.gpg
sudo chmod a+r /etc/apt/keyrings/docker.gpg

echo \
  "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.gpg] https://download.docker.com/linux/ubuntu \
  $(. /etc/os-release && echo "$VERSION_CODENAME") stable" | \
  sudo tee /etc/apt/sources.list.d/docker.list > /dev/null

sudo apt-get update -y
sudo apt-get install -y docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin

sudo usermod -aG docker $USER

echo "=== [3/5] Instalando Git ==="
sudo apt-get install -y git

echo "=== [4/5] Abrindo porta 8080 no firewall do Ubuntu ==="
sudo iptables -I INPUT -p tcp --dport 8080 -j ACCEPT
sudo iptables -I INPUT -p tcp --dport 80 -j ACCEPT
# Persistir regras
sudo apt-get install -y iptables-persistent
sudo netfilter-persistent save

echo "=== [5/5] Clonando e subindo a aplicação ==="
cd ~
git clone https://github.com/gosom/google-maps-scraper.git extrator-maps
cd extrator-maps

# Copiar docker-compose de produção se existir
# (você pode substituir pelo seu fork depois)

sudo docker compose -f docker-compose.prod.yml up -d --build

echo ""
echo "=============================================="
echo "  Instalação concluída!"
echo "  Acesse: http://$(curl -s ifconfig.me):8080"
echo "=============================================="
