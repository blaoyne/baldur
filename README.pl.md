<p align="center"><img src="ui/img/login.jpg" width="280" alt="Baldur"></p>

# Baldur

Aktualizacje i podgląd domowego Proxmoxa na jednej stronie: host Proxmox VE, Proxmox Backup Server, kontenery LXC
i inne maszyny z Debianem albo Ubuntu. Baldur łączy się po SSH i nie instaluje na maszynach żadnego agenta.

[English](README.md) · [Instalacja](docs/INSTALL.pl.md) · [Dziennik zmian](CHANGELOG.pl.md) · [Bezpieczeństwo (EN)](SECURITY.md)

![Pulpit](docs/img/dashboard.png)

| Układ Nabrzeże | Monitoring |
|---|---|
| ![Układ Nabrzeże](docs/img/quayside.png) | ![Monitoring](docs/img/monitoring.png) |

| Karta maszyny z kontenerami Dockera | Sieć hosta: mosty, VLAN-y, maszyny |
|---|---|
| ![Karta maszyny z kontenerami Dockera](docs/img/machine.png) | ![Sieć hosta: mosty, VLAN-y, maszyny](docs/img/network.png) |

| Kopie z przebiegiem na żywo | Przepisy na kontenery |
|---|---|
| ![Kopie z przebiegiem na żywo](docs/img/backups.png) | ![Przepisy na kontenery](docs/img/new-container.png) |

| Mapa dysku | Aktualizacja na żywo |
|---|---|
| ![Mapa dysku](docs/img/disk.png) | ![Aktualizacja na żywo](docs/img/update.png) |

<p align="center"><img src="docs/img/phone.png" width="760" alt="Baldur na telefonie"></p>

## Co robi

- **Aktualizacje:** sprawdzenie, plan na sucho, snapshot przed każdym kontenerem, przebieg na żywo, wybrane pakiety, historia
- **Bezpieczny przebieg:** tam, gdzie Baldur ma roota, aktualizacja to osobne zadanie systemd. Przeżywa zerwanie połączenia
  i restart Baldura, a nie ruszy, gdyby miała usunąć `proxmox-ve` albo `proxmox-backup-server`
- **Usługi:** sprawdza Twoje adresy przed aktualizacją i po niej, ostrzega o kończących się certyfikatach
- **Podgląd:** zużycie na żywo, historia z API Proxmoxa, migawki, backupy, opcje kontenerów i hosta
- **Narzędzia:** sprzątanie, odzyskiwanie miejsca, naprawa apt, dziennik, Oh My Zsh, terminal, mapa dysku, testy prędkości, kreator kontenera
- **Przywracanie:** kontener z kopii jako nowy obok albo w miejsce obecnego, z kopią bezpieczeństwa przed nadpisaniem
- **Logowanie:** hasło, kod z aplikacji albo odcisk palca i Face ID; osobne konta tylko do podglądu
- **Okno serwisowe:** samodzielne aktualizacje wybranych kontenerów i hostów, z raportem
- **Co gdzie działa:** kontenery Dockera i usługi każdej maszyny, z portami i adresami; logi na żywo, uruchamianie, restart i zatrzymywanie kontenerów
- **Serwer syslog:** wpisy z routera, przełączników i innych urządzeń (także zdarzenia UniFi), na żywo i z szukaniem; UDP i TCP, domyślnie wyłączony
- **Stacki Dockera:** edycja docker-compose.yml i .env z podglądem zmian, migawką, sprawdzeniem usług i powrotem do poprzedniej wersji; przejmowanie stacków z Portainera i kontenerów bez pliku compose
- **Obrazy Dockera:** wykrywa nowsze obrazy i na polecenie aktualizuje usługi z plikiem compose, z migawką przed zmianą
- **Dyski i pliki:** stan S.M.A.R.T. maszyn fizycznych, wgrywanie plików przeciągnięciem na maszynę
- **Powiadomienia:** Home Assistant, ntfy, Pushover
- **Języki:** polski, angielski, niemiecki, hiszpański. Działa na telefonie i tablecie

Maszyn wirtualnych Baldur nie aktualizuje przez Proxmoxa. VM z Debianem albo Ubuntu dodaj jako osobny host SSH.

## Pokaz bez serwerów

Potrzebne Go 1.26 lub nowsze: `go run ./cmd/baldur -demo -dev 127.0.0.1:8080`, potem <http://127.0.0.1:8080>.

## Instalacja

- **Serwer** (LXC z Debianem): `baldur-server-*-linux-amd64.tar.gz` z Releases, opis w [docs/INSTALL.pl.md](docs/INSTALL.pl.md)
- **Windows:** `baldur-*-win64.zip` z Releases – to samo w oknie (WebView2 jest w Windows 10/11). Plik nie ma podpisu cyfrowego,
  więc Windows może ostrzegać

## Bezpieczeństwo

Baldur ma dostęp roota do Twoich maszyn. Trzymaj go w sieci domowej albo za VPN, nie wystawiaj do internetu.

## Zgłaszanie błędów

O programie → **Zgłoś błąd…** przygotuje raport z ukrytymi nazwami, adresami i hasłami i otworzy formularz na GitHubie.
Baldur sam niczego nie wysyła. Zgłoszenia są publiczne, więc przeczytaj raport, zanim go wkleisz.

Licencja: [MIT](LICENSE) © Ultima Tytus Łukaszewicz (Blåøyne). Dołączone czcionki i biblioteki: [THIRD-PARTY.md](THIRD-PARTY.md).
