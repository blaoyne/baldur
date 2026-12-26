# nazwa: Syncthing
# opis: synchronizacja plików
# ikona: sync
# kolor: #4FA3D9
# zasoby: 1 1024 256 32
# port: 8384
# konto: admin
# strona: /rest/noauth/health
# dokumentacja: https://docs.syncthing.net/
# kolejność: 90
#@ repozytorium
apt-get update -q
apt-get install -y -q ca-certificates curl
mkdir -p /etc/apt/keyrings
curl -fsSL -o /etc/apt/keyrings/syncthing-archive-keyring.gpg https://syncthing.net/release-key.gpg
echo "deb [signed-by=/etc/apt/keyrings/syncthing-archive-keyring.gpg] https://apt.syncthing.net/ syncthing stable-v2" > /etc/apt/sources.list.d/syncthing.list
apt-get update -q
#@ instalacja
apt-get install -y -q syncthing
#@ konfiguracja
# osobne konto bez logowania; synchronizowane katalogi trafiają do /srv/sync
id syncthing >/dev/null 2>&1 || useradd --system --create-home --home-dir /var/lib/syncthing --shell /usr/sbin/nologin syncthing
install -d -o syncthing -g syncthing /srv/sync
printf '%s' "$PASS" | runuser -u syncthing -- env HOME=/var/lib/syncthing STNOPORTPROBING=1 syncthing generate --gui-user="$ADMIN" --gui-password=-
mkdir -p /etc/systemd/system/syncthing@syncthing.service.d
cat > /etc/systemd/system/syncthing@syncthing.service.d/baldur.conf <<EOF
[Service]
Environment=STGUIADDRESS=http://0.0.0.0:$PORT
EOF
systemctl daemon-reload
systemctl enable --now syncthing@syncthing.service
