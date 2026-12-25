# Baldur na LXC

## Instalacja (jako root w kontenerze z Debianem)

```
tar xzf baldur-server-VERSION-linux-amd64.tar.gz
cd baldur-server-VERSION
sh install.sh ADRES_IP_REVERSE_PROXY
```

Skrypt zakłada użytkownika `baldur`, usługę `baldur.service` na porcie **8791**, pyta o login i hasło do strony,
tworzy klucz SSH i na końcu go wypisuje. Dane leżą w `/var/lib/baldur`, program w `/var/lib/baldur/bin/baldur`.
Przy pierwszym wejściu na stronę wpisz w Ustawieniach adres hosta Proxmox VE.

## Aktualizacja

- **W przeglądarce:** upuść `baldur-server-*-linux-amd64.tar.gz` w oknie Baldura. Poprzednia wersja zostaje jako
  `bin/baldur.prev`; gdy nowa nie wstanie 3 razy z rzędu, `guard.sh` wraca do starej.
- **Ręcznie:** to samo polecenie `sh install.sh …` z nowej paczki. Konto, klucz, ustawienia i logi zostają.

## Klucz SSH na maszynach

W Baldurze: **Ustawienia → Logowanie kluczem → Skonfiguruj…** przy każdym hoście (hasło raz). Albo ręcznie,
z ograniczeniem do adresu kontenera Baldura (musi być wtedy stały):

```
echo 'from="ADRES_KONTENERA_BALDURA" ssh-ed25519 AAAA… baldur@…' >> /root/.ssh/authorized_keys
```

Kontenery LXC nie potrzebują kluczy – Baldur wchodzi do nich przez host Proxmox VE (`pct exec`).
Host ze zwykłym użytkownikiem (np. `user@host.example.com`): **Przygotuj host…** dopisze regułę sudo tylko dla `apt-get`.
Odciski kluczy serwerów są w Ustawieniach; porównaj na serwerze: `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`.

## Reverse proxy (np. Nginx Proxy Manager)

- przekierowanie na `http://ADRES_KONTENERA_BALDURA:8791`, HTTPS, dostęp tylko z LAN/VPN
- w konfiguracji zaawansowanej (bez tego stan nie przychodzi na żywo):
  ```
  proxy_buffering off;
  proxy_read_timeout 1h;
  ```

## API Proxmoxa (opcjonalnie)

Ustawienia → Proxmox API → „Jak założyć token”. Daje historię, zasilanie, migawki i backupy; bez tokena działa reszta.

## Czas

Strefę Baldur bierze z przeglądarki przy pierwszym wejściu; zmienisz ją w Ustawieniach → Harmonogram i powiadomienia.
`Environment=BALDUR_TZ=Europe/Berlin` w `baldur.service` ma pierwszeństwo (`system` – strefa systemu).

## Zadania na maszynach

- Aktualizacja to jednostka systemd na hoście, do którego Baldur łączy się po SSH: `baldur-self` albo `baldur-ct<ID>`.
  Podgląd: `systemctl status baldur-ct101`, `journalctl -u baldur-ct101`.
- Log i kod wyjścia: `/var/log/baldur/<ID>.log` i `<ID>.rc` (20 ostatnich). Użytkownik bez roota: proces odłączony od SSH,
  log w `~/.baldur/logi`.
- Kolejka leży w `/var/lib/baldur/zadanie.json` na czas zadania; po restarcie Baldur do niego wraca.

## Pomoc

- Logi usługi: `journalctl -u baldur`; przebiegi zadań: `/var/lib/baldur/logi`.
- Zgubiony telefon i kody zapasowe (konto administratora): `runuser -u baldur -- env HOME=/var/lib/baldur BALDUR_HOME=/var/lib/baldur baldur 2fa-off`
