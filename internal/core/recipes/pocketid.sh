# nazwa: Pocket ID
# opis: jedno logowanie do usług
# ikona: key
# kolor: #E0B04A
# zasoby: 1 512 256 8
# port: 1411
# docker: tak
# publiczny: wymagany
# strona: /healthz
# pierwsze: /signup/setup
# dokumentacja: https://pocket-id.org/docs
# kolejność: 60
#@ konfiguracja
mkdir -p /opt/pocket-id
cd /opt/pocket-id
cat > docker-compose.yml <<EOF
services:
  pocket-id:
    image: ghcr.io/pocket-id/pocket-id:v3
    restart: unless-stopped
    env_file: pocket-id.env
    ports:
      - "$PORT:1411"
    volumes:
      - data:/app/data
      - cache:/app/cache
volumes:
  data:
  cache:
EOF
(umask 077; cat > pocket-id.env <<EOF
APP_URL=$BASE
ENCRYPTION_KEY=$SECRET
TRUST_PROXY=true
PUID=1000
PGID=1000
ANALYTICS_DISABLED=true
EOF
)
#@ pobranie i start
cd /opt/pocket-id
docker compose --progress plain pull -q
docker compose --progress plain up -d
