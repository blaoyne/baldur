# nazwa: Stirling-PDF
# opis: narzędzia do PDF
# ikona: file
# kolor: #E0605B
# zasoby: 2 3072 512 16
# port: 8080
# konto: admin
# docker: tak
# strona: /api/v1/info/status
# czekaj: 420
# dokumentacja: https://docs.stirlingpdf.com/
# kolejność: 70
#@ konfiguracja
mkdir -p /opt/stirling-pdf
cd /opt/stirling-pdf
cat > docker-compose.yml <<EOF
services:
  stirling-pdf:
    image: stirlingtools/stirling-pdf:latest
    restart: unless-stopped
    env_file: stirling-pdf.env
    ports:
      - "$PORT:8080"
    volumes:
      - configs:/configs
      - logs:/logs
volumes:
  configs:
  logs:
EOF
# nazwa i hasło działają tylko przy pierwszym starcie; Stirling-PDF poprosi o zmianę hasła przy logowaniu
(umask 077; cat > stirling-pdf.env <<EOF
DISABLE_ADDITIONAL_FEATURES=false
SECURITY_ENABLELOGIN=true
SECURITY_INITIALLOGIN_USERNAME=$ADMIN
SECURITY_INITIALLOGIN_PASSWORD=$PASS
SYSTEM_ENABLEANALYTICS=false
EOF
)
#@ pobranie i start
cd /opt/stirling-pdf
docker compose --progress plain pull -q
docker compose --progress plain up -d
