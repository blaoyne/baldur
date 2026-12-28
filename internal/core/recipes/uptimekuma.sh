# nazwa: Uptime Kuma
# opis: pilnuje, czy usługi działają
# ikona: pulse
# kolor: #5CDD8B
# zasoby: 1 1024 256 8
# port: 3001
# docker: tak
# pierwsze: /setup
# dokumentacja: https://github.com/louislam/uptime-kuma/wiki
# kolejność: 170
#@ konfiguracja
mkdir -p /opt/uptime-kuma
cd /opt/uptime-kuma
cat > docker-compose.yml <<EOF
services:
  uptime-kuma:
    image: louislam/uptime-kuma:2
    container_name: uptime-kuma
    restart: unless-stopped
    ports:
      - "$PORT:3001"
    volumes:
      - ./data:/app/data
EOF
#@ pobranie i start
cd /opt/uptime-kuma
docker compose --progress plain pull -q
docker compose --progress plain up -d
