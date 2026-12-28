# nazwa: iVentoy
# opis: instalacja systemów przez sieć (PXE)
# ikona: net
# kolor: #E0A04A
# zasoby: 1 1024 256 64
# port: 26000
# port stały: tak
# uprzywilejowany: tak
# uwaga: Kontener będzie uprzywilejowany: root w nim to root na hoście. iVentoy nie ma logowania, a po naciśnięciu Start w trybie „Internal” sam rozdaje adresy; gdy robi to router, najpierw zmień w iVentoy tryb serwera DHCP.
# dokumentacja: https://www.iventoy.com/en/doc_start.html
# kolejność: 160
#@ pobranie
apt-get update -q
apt-get install -y -q ca-certificates curl
ver=$(curl -fsSLI -o /dev/null -w '%{url_effective}' https://github.com/ventoy/PXE/releases/latest | sed 's|.*/v||')
case "$ver" in [0-9]*) ;; *) echo "błąd: nie udało się ustalić wydania iVentoy"; exit 1 ;; esac
echo "wydanie $ver"
cd /tmp
ok=
for n in "iventoy-$ver-linux-x86_64-free.tar.gz" "iventoy-$ver-linux-free.tar.gz"; do
  if curl -fsSL -o iventoy.tgz "https://github.com/ventoy/PXE/releases/download/v$ver/$n"; then ok=1; break; fi
done
[ -n "$ok" ] || { echo "błąd: nie ma pliku iVentoy dla Linuksa"; exit 1; }
mkdir -p /opt/iventoy
tar -xzf iventoy.tgz -C /opt/iventoy --strip-components=1
rm -f iventoy.tgz
mkdir -p /opt/iventoy/data /opt/iventoy/iso
#@ usługa
cat > /etc/systemd/system/iventoy.service <<EOF
[Unit]
Description=iVentoy
Wants=network-online.target
After=network-online.target

[Service]
Type=forking
WorkingDirectory=/opt/iventoy
Environment=IVENTOY_API_ALL=1
Environment=LIBRARY_PATH=/opt/iventoy/lib/lin64
Environment=LD_LIBRARY_PATH=/opt/iventoy/lib/lin64
ExecStart=/bin/bash /opt/iventoy/iventoy.sh -R start
ExecStop=/bin/bash /opt/iventoy/iventoy.sh stop
PIDFile=/run/iventoy.pid
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
EOF
systemctl daemon-reload
systemctl enable --now iventoy
echo "obrazy ISO: /opt/iventoy/iso"
