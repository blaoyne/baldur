# nazwa: Forgejo
# opis: repozytoria Git
# ikona: archive
# kolor: #E08B5E
# zasoby: 2 1024 512 16
# port: 3000
# konto: gitadmin
# zakazane: admin
# docker: tak
# dokumentacja: https://forgejo.org/docs/latest/
# kolejność: 30
#@ konfiguracja
mkdir -p /opt/forgejo/data
chown 1000:1000 /opt/forgejo/data
cd /opt/forgejo
cat > docker-compose.yml <<EOF
services:
  forgejo:
    image: codeberg.org/forgejo/forgejo:17
    restart: unless-stopped
    env_file: forgejo.env
    ports:
      - "$PORT:3000"
      - "2222:22"
    volumes:
      - ./data:/data
      - /etc/localtime:/etc/localtime:ro
EOF
(umask 077; cat > forgejo.env <<EOF
USER_UID=1000
USER_GID=1000
FORGEJO__database__DB_TYPE=sqlite3
FORGEJO__server__DOMAIN=$HOST
FORGEJO__server__ROOT_URL=$BASE/
FORGEJO__server__SSH_DOMAIN=$HOST
FORGEJO__server__SSH_PORT=2222
FORGEJO__security__INSTALL_LOCK=true
FORGEJO__security__SECRET_KEY=$SECRET
FORGEJO__service__DISABLE_REGISTRATION=true
EOF
)
#@ pobranie i start
cd /opt/forgejo
docker compose --progress plain pull -q
docker compose --progress plain up -d
#@ konto administratora
cd /opt/forgejo
wait_http
docker compose exec -T -u git forgejo sh -c 'b=$(command -v forgejo || command -v gitea) && exec "$b" admin user create "$@"' sh \
  --admin --username "$ADMIN" --password "$PASS" --email "$ADMIN@example.com" --must-change-password=false
