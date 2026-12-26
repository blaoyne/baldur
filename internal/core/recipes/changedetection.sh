# nazwa: changedetection.io
# opis: śledzi zmiany stron
# ikona: search
# kolor: #D4A54A
# zasoby: 1 1024 512 8
# port: 5000
# hasło: tak
# docker: tak
# dokumentacja: https://github.com/dgtlmoon/changedetection.io
# kolejność: 50
#@ konfiguracja
mkdir -p /opt/changedetection
cd /opt/changedetection
cat > docker-compose.yml <<EOF
services:
  changedetection:
    image: ghcr.io/dgtlmoon/changedetection.io:latest
    restart: unless-stopped
    hostname: changedetection
    env_file: changedetection.env
    ports:
      - "$PORT:5000"
    volumes:
      - data:/datastore
volumes:
  data:
EOF
(umask 077; cat > changedetection.env <<EOF
BASE_URL=$BASE
SALTED_PASS=$SALTED
TZ=$ZONE
ALLOW_NOTIFICATION_DESTINATION_IANA_PRIVATE=true
EOF
)
#@ pobranie i start
cd /opt/changedetection
docker compose --progress plain pull -q
docker compose --progress plain up -d
