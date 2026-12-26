# Wspólne kroki przepisów z Dockerem: oficjalne repozytorium Dockera, silnik i próba uruchomienia kontenera.
#@ repozytorium Dockera
apt-get update -q
apt-get install -y -q ca-certificates curl
install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/debian/gpg -o /etc/apt/keyrings/docker.asc
chmod a+r /etc/apt/keyrings/docker.asc
cat > /etc/apt/sources.list.d/docker.sources <<EOF
Types: deb
URIs: https://download.docker.com/linux/debian
Suites: $(. /etc/os-release && echo "$VERSION_CODENAME")
Components: stable
Architectures: $(dpkg --print-architecture)
Signed-By: /etc/apt/keyrings/docker.asc
EOF
apt-get update -q
#@ instalacja Dockera
apt-get install -y -q docker-ce docker-ce-cli containerd.io docker-buildx-plugin docker-compose-plugin
systemctl enable --now docker
if ! out=$(docker run --rm hello-world 2>&1); then
  printf '%s\n' "$out"
  case "$out" in *ip_unprivileged_port_start*) echo "błąd: Docker nie wystartuje w tym kontenerze, dopóki na hoście jest stary pakiet lxc-pve – zaktualizuj host Proxmox";; esac
  exit 1
fi
docker image rm hello-world >/dev/null 2>&1 || true
docker --version
