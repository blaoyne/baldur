# nazwa: ntfy
# opis: powiadomienia
# ikona: pulse
# kolor: #5FB98A
# zasoby: 1 512 256 4
# port: 80
# konto: admin
# strona: /v1/health
# dokumentacja: https://docs.ntfy.sh/
# kolejność: 10
#@ repozytorium
apt-get update -q
apt-get install -y -q ca-certificates curl
mkdir -p /etc/apt/keyrings
curl -fsSL -o /etc/apt/keyrings/ntfy.gpg https://archive.ntfy.sh/apt/keyring.gpg
echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/ntfy.gpg] https://archive.ntfy.sh/apt stable main" > /etc/apt/sources.list.d/ntfy.list
apt-get update -q
#@ instalacja
apt-get install -y -q ntfy
#@ konfiguracja
[ -e /etc/ntfy/server.yml.orig ] || cp /etc/ntfy/server.yml /etc/ntfy/server.yml.orig
cat > /etc/ntfy/server.yml <<EOF
base-url: "$BASE"
listen-http: ":$PORT"
cache-file: "/var/cache/ntfy/cache.db"
auth-file: "/var/lib/ntfy/user.db"
auth-default-access: "deny-all"
enable-login: true
attachment-cache-dir: "/var/cache/ntfy/attachments"
behind-proxy: $PROXIED
EOF
systemctl enable ntfy
systemctl restart ntfy
for _ in $(seq 1 30); do [ -s /var/lib/ntfy/user.db ] && break; sleep 1; done
NTFY_PASSWORD="$PASS" ntfy user add --role=admin "$ADMIN"
# osobne konto dla Baldura: może tylko wysyłać i tylko na temat „baldur”
if [ "$LINK" = 1 ]; then
  NTFY_PASSWORD="$SECRET" ntfy user add baldur
  ntfy access baldur baldur write-only
  echo "@@token $(ntfy token add --label=baldur baldur 2>&1 | grep -o 'tk_[a-z0-9]*' | head -1)"
fi
chown -R ntfy:ntfy /var/lib/ntfy
systemctl restart ntfy
