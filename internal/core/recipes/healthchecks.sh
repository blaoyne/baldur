# nazwa: Healthchecks
# opis: pilnuje zadań
# ikona: heal
# kolor: #B58CE0
# zasoby: 1 1024 512 8
# port: 8000
# konto: admin@example.com
# mail: tak
# docker: tak
# strona: /health
# dokumentacja: https://healthchecks.io/docs/self_hosted/
# kolejność: 40
#@ konfiguracja
mkdir -p /opt/healthchecks
cd /opt/healthchecks
cat > docker-compose.yml <<EOF
services:
  web:
    image: healthchecks/healthchecks:latest
    restart: unless-stopped
    env_file: healthchecks.env
    ports:
      - "$PORT:8000"
    volumes:
      - data:/data
volumes:
  data:
EOF
(umask 077; cat > healthchecks.env <<EOF
DB=sqlite
DB_NAME=/data/hc.sqlite
DEBUG=False
SECRET_KEY=$SECRET
SITE_ROOT=$BASE
SITE_NAME=Healthchecks
ALLOWED_HOSTS=$HOSTS
REGISTRATION_OPEN=False
INTEGRATIONS_ALLOW_PRIVATE_IPS=True
GUNICORN_WORKERS=2
EOF
)
#@ pobranie i start
cd /opt/healthchecks
docker compose --progress plain pull -q
docker compose --progress plain up -d
#@ konto administratora
cd /opt/healthchecks
wait_http
docker compose exec -T web /opt/healthchecks/manage.py createsuperuser --email "$ADMIN" --password "$PASS"
