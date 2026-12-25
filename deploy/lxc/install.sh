#!/bin/sh
# Baldur – install or update on an LXC container (Debian), as root.
#   sh install.sh <reverse proxy IP> [port]      e.g.  sh install.sh 192.168.1.10
# Running it again updates Baldur: account, SSH key, settings and logs are kept.
# The program lives in /var/lib/baldur/bin, so the service can replace it itself (drop a package in the browser);
# /usr/local/bin/baldur is a symlink to it.
set -e
PROXY="${1:?Give the IP of your reverse proxy, e.g.: sh install.sh 192.168.1.10}"
PORT="${2:-8791}"
DIR=/var/lib/baldur
BIN=$DIR/bin
cd "$(dirname "$0")"
[ "$(id -u)" = 0 ] || { echo "Run as root."; exit 1; }

if ! id baldur >/dev/null 2>&1; then
	useradd --system --home-dir "$DIR" --create-home --shell /usr/sbin/nologin baldur
	echo "Created user baldur"
fi
install -d -o baldur -g baldur -m 0750 "$DIR"

systemctl stop baldur 2>/dev/null || true
install -d -o baldur -g baldur -m 0750 "$BIN"
rm -f "$BIN/baldur.new" "$BIN/update-pending" "$BIN/update-rolledback"
install -o baldur -g baldur -m 0755 baldur "$BIN/baldur"
install -o root -g root -m 0755 guard.sh "$BIN/guard.sh"
# old installations had a regular file here
rm -f /usr/local/bin/baldur
ln -s "$BIN/baldur" /usr/local/bin/baldur
sed -e "s/@PORT@/$PORT/" -e "s/@PROXY@/$PROXY/" baldur.service > /etc/systemd/system/baldur.service

run() { runuser -u baldur -- env HOME="$DIR" BALDUR_HOME="$DIR" "$@"; }

if [ ! -f "$DIR/konto.json" ]; then
	echo
	echo "Login and password for the Baldur site:"
	run /usr/local/bin/baldur password
fi
PUB="$(run /usr/local/bin/baldur key)"

systemctl daemon-reload
systemctl enable --now baldur >/dev/null
sleep 1
if command -v curl >/dev/null 2>&1 && curl -fsS "http://127.0.0.1:$PORT/healthz" >/dev/null 2>&1; then
	echo "Baldur $(/usr/local/bin/baldur version | cut -d' ' -f2) is running on port $PORT ✓"
else
	echo "Check: systemctl status baldur ; journalctl -u baldur -n 50"
fi
echo
echo "Baldur's public key – add it on the Proxmox VE host and the other machines"
echo "(or in Baldur: Settings → Key login → Set up…):"
echo
echo "$PUB"
