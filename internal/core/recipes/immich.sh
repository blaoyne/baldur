# nazwa: Immich
# opis: zdjęcia i filmy
# ikona: cam
# kolor: #ED79B5
# zasoby: 4 6144 1024 100
# port: 2283
# docker: tak
# strona: /api/server/ping
# pierwsze: /auth/register
# czekaj: 600
# dokumentacja: https://docs.immich.app/
# kolejność: 110
#@ konfiguracja
# pliki z bieżącego wydania, tak jak w instrukcji Immich
mkdir -p /opt/immich
cd /opt/immich
curl -fsSL -o docker-compose.yml https://github.com/immich-app/immich/releases/latest/download/docker-compose.yml
(umask 077; curl -fsSL -o .env https://github.com/immich-app/immich/releases/latest/download/example.env)
sed -i "s|^#* *TZ=.*|TZ=$ZONE|; s|^DB_PASSWORD=.*|DB_PASSWORD=$(printf %s "$SECRET" | sha256sum | cut -c1-40)|" .env
# w pliku wydania port jest wpisany na stałe
grep -q "2283:2283" docker-compose.yml || { echo "błąd: plik wydania Immich ma inny układ niż zwykle"; exit 1; }
sed -i "s|2283:2283|$PORT:2283|" docker-compose.yml
docker compose config -q
#@ pobranie i start
cd /opt/immich
docker compose --progress plain pull -q
docker compose --progress plain up -d
echo "zdjęcia: /opt/immich/library"
