# nazwa: Karakeep
# opis: zakładki i notatki
# ikona: archive
# kolor: #6FA8E8
# zasoby: 2 3072 512 20
# port: 3000
# docker: tak
# strona: /signin
# pierwsze: /signup
# czekaj: 300
# dokumentacja: https://docs.karakeep.app/
# kolejność: 80
#@ konfiguracja
mkdir -p /opt/karakeep
cd /opt/karakeep
cat > docker-compose.yml <<EOF
services:
  web:
    image: ghcr.io/karakeep-app/karakeep:release
    restart: unless-stopped
    env_file: karakeep.env
    environment:
      MEILI_ADDR: http://meilisearch:7700
      BROWSER_WEB_URL: http://chrome:9222
      DATA_DIR: /data
    ports:
      - "$PORT:3000"
    volumes:
      - data:/data
  chrome:
    image: ghcr.io/karakeep-app/karakeep-chrome:release
    restart: unless-stopped
    init: true
    command:
      - --disable-gpu
      - --disable-dev-shm-usage
      - --hide-scrollbars
      - --disable-blink-features=AutomationControlled
      - --window-size=1440,900
  meilisearch:
    image: getmeili/meilisearch:v1.55.0
    restart: unless-stopped
    env_file: karakeep.env
    environment:
      MEILI_NO_ANALYTICS: "true"
    volumes:
      - meilisearch:/meili_data
volumes:
  data:
  meilisearch:
EOF
(umask 077; cat > karakeep.env <<EOF
NEXTAUTH_URL=$BASE
NEXTAUTH_SECRET=$SECRET
MEILI_MASTER_KEY=$(printf %s "$SECRET" | sha256sum | cut -c1-48)
EOF
)
#@ pobranie i start
cd /opt/karakeep
docker compose --progress plain pull -q
docker compose --progress plain up -d
