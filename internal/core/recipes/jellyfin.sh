# nazwa: Jellyfin
# opis: filmy, seriale i muzyka
# ikona: play
# kolor: #A66BD6
# zasoby: 4 4096 512 32
# port: 8096
# strona: /health
# pierwsze: /web/
# dokumentacja: https://jellyfin.org/docs/
# kolejność: 120
#@ repozytorium
apt-get update -q
apt-get install -y -q ca-certificates curl gnupg
mkdir -p /etc/apt/keyrings
curl -fsSL https://repo.jellyfin.org/jellyfin_team.gpg.key | gpg --dearmor --yes -o /etc/apt/keyrings/jellyfin.gpg
chmod 644 /etc/apt/keyrings/jellyfin.gpg
cat > /etc/apt/sources.list.d/jellyfin.sources <<EOF
Types: deb
URIs: https://repo.jellyfin.org/debian
Suites: $(. /etc/os-release && echo "$VERSION_CODENAME")
Components: main
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/jellyfin.gpg
EOF
apt-get update -q
#@ instalacja
apt-get install -y -q jellyfin
#@ konfiguracja
if [ "$PORT" != 8096 ]; then
  systemctl stop jellyfin
  cat > /etc/jellyfin/network.xml <<EOF
<?xml version="1.0" encoding="utf-8"?>
<NetworkConfiguration>
  <InternalHttpPort>$PORT</InternalHttpPort>
  <PublicHttpPort>$PORT</PublicHttpPort>
</NetworkConfiguration>
EOF
  chown jellyfin:jellyfin /etc/jellyfin/network.xml
fi
install -d /srv/media
systemctl enable jellyfin
systemctl restart jellyfin
echo "katalog na filmy: /srv/media"
