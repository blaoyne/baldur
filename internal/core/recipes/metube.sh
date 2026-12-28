# nazwa: MeTube
# opis: pobieranie filmów z sieci
# ikona: dl
# kolor: #E0645C
# zasoby: 2 1024 256 32
# port: 8081
# docker: tak
# dokumentacja: https://github.com/alexta69/metube
# kolejność: 130
#@ konfiguracja
mkdir -p /opt/metube /srv/pobrane
cd /opt/metube
cat > docker-compose.yml <<EOF
services:
  metube:
    image: ghcr.io/alexta69/metube:latest
    container_name: metube
    restart: unless-stopped
    ports:
      - "$PORT:8081"
    volumes:
      - /srv/pobrane:/downloads
EOF
#@ pobranie i start
cd /opt/metube
docker compose --progress plain pull -q
docker compose --progress plain up -d
echo "pobrane pliki: /srv/pobrane"
