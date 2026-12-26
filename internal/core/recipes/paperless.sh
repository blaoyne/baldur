# nazwa: Paperless-ngx
# opis: archiwum dokumentów
# ikona: file
# kolor: #6FA8E8
# zasoby: 2 3072 1024 24
# port: 8000
# konto: admin
# docker: tak
# czekaj: 600
# dokumentacja: https://docs.paperless-ngx.com/
# kolejność: 20
#@ konfiguracja
mkdir -p /opt/paperless/consume /opt/paperless/export
cd /opt/paperless
cat > docker-compose.yml <<EOF
services:
  broker:
    image: docker.io/valkey/valkey:9-alpine
    restart: unless-stopped
    volumes:
      - redisdata:/data
  webserver:
    image: ghcr.io/paperless-ngx/paperless-ngx:latest
    restart: unless-stopped
    depends_on:
      - broker
    ports:
      - "$PORT:8000"
    volumes:
      - data:/usr/src/paperless/data
      - media:/usr/src/paperless/media
      - ./export:/usr/src/paperless/export
      - ./consume:/usr/src/paperless/consume
    env_file: docker-compose.env
    environment:
      PAPERLESS_REDIS: redis://broker:6379
      PAPERLESS_DBENGINE: sqlite
volumes:
  data:
  media:
  redisdata:
EOF
(umask 077; cat > docker-compose.env <<EOF
PAPERLESS_SECRET_KEY=$SECRET
PAPERLESS_URL=$BASE
PAPERLESS_ALLOWED_HOSTS=$HOSTS
PAPERLESS_TIME_ZONE=$ZONE
PAPERLESS_OCR_LANGUAGE=$OCR
PAPERLESS_ADMIN_USER=$ADMIN
PAPERLESS_ADMIN_PASSWORD=$PASS
EOF
)
# polskiego nie ma w obrazie – doinstaluje się przy starcie
case "$OCR" in pol*) echo "PAPERLESS_OCR_LANGUAGES=pol" >> docker-compose.env;; esac
#@ pobranie i start
cd /opt/paperless
docker compose --progress plain pull -q
docker compose --progress plain up -d
