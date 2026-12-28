# nazwa: qBittorrent
# opis: pobieranie torrentów
# ikona: down
# kolor: #4C8BD9
# zasoby: 2 1024 256 32
# port: 8080
# konto: admin
# dokumentacja: https://github.com/qbittorrent/qBittorrent/wiki
# kolejność: 140
#@ instalacja
apt-get update -q
apt-get install -y -q ca-certificates curl python3-minimal qbittorrent-nox
#@ konfiguracja
id qbittorrent >/dev/null 2>&1 || useradd --system --create-home --home-dir /var/lib/qbittorrent --shell /usr/sbin/nologin qbittorrent
install -d -o qbittorrent -g qbittorrent /srv/pobrane
install -d -o qbittorrent -g qbittorrent -m 700 /var/lib/qbittorrent/.config /var/lib/qbittorrent/.config/qBittorrent
# hasło w postaci, jaką zapisuje sam qBittorrent: sól i PBKDF2-SHA512
hash=$(printf '%s' "$PASS" | python3 -c '
import base64, hashlib, os, sys
s = os.urandom(16)
print(base64.b64encode(s).decode() + ":" + base64.b64encode(hashlib.pbkdf2_hmac("sha512", sys.stdin.buffer.read(), s, 100000)).decode())')
(umask 077; cat > /var/lib/qbittorrent/.config/qBittorrent/qBittorrent.conf <<EOF
[LegalNotice]
Accepted=true

[BitTorrent]
Session\\DefaultSavePath=/srv/pobrane

[Preferences]
WebUI\\Port=$PORT
WebUI\\Username=$ADMIN
WebUI\\Password_PBKDF2="@ByteArray($hash)"
EOF
)
chown -R qbittorrent:qbittorrent /var/lib/qbittorrent
cat > /etc/systemd/system/qbittorrent.service <<EOF
[Unit]
Description=qBittorrent
Wants=network-online.target
After=network-online.target

[Service]
User=qbittorrent
Group=qbittorrent
UMask=0002
Environment=HOME=/var/lib/qbittorrent
ExecStart=/usr/bin/qbittorrent-nox
Restart=on-failure
TimeoutStopSec=120

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable --now qbittorrent
echo "pobrane pliki: /srv/pobrane"
