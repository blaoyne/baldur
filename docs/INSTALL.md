# Installing Baldur on LXC

## Install (as root, in a Debian container)

```
tar xzf baldur-server-VERSION-linux-amd64.tar.gz
cd baldur-server-VERSION
sh install.sh REVERSE_PROXY_IP
```

The script creates the user `baldur` and the service `baldur.service` on port **8791**, asks for a login and password for the
site, creates an SSH key and prints it. Data is in `/var/lib/baldur`, the program in `/var/lib/baldur/bin/baldur`.
On your first visit, enter the address of the Proxmox VE host in Settings.

## Update

- **In the browser:** drop `baldur-server-*-linux-amd64.tar.gz` onto the Baldur page. The previous version is kept as
  `bin/baldur.prev`; if the new one fails to start 3 times in a row, `guard.sh` restores it.
- **By hand:** run the same `sh install.sh …` from the new package. Account, key, settings and logs are kept.

## SSH key on your machines

In Baldur: **Settings → Key login → Set up…** for each host (password needed once). Or by hand, limited to the address of
Baldur's container (which must then be static):

```
echo 'from="BALDUR_CONTAINER_IP" ssh-ed25519 AAAA… baldur@…' >> /root/.ssh/authorized_keys
```

LXC containers need no keys – Baldur enters them through the Proxmox VE host (`pct exec`).
For a host with a regular user (e.g. `user@host.example.com`), **Prepare host…** adds a sudo rule for `apt-get` only.
Server key fingerprints are shown in Settings; compare on the server: `ssh-keygen -lf /etc/ssh/ssh_host_ed25519_key.pub`.

## Reverse proxy (e.g. Nginx Proxy Manager)

- forward to `http://BALDUR_CONTAINER_IP:8791`, use HTTPS, allow access only from LAN/VPN
- in the advanced configuration (without this, live status does not arrive):
  ```
  proxy_buffering off;
  proxy_read_timeout 1h;
  ```

## Proxmox API (optional)

Settings → Proxmox API → “How to create a token”. Adds history, power, snapshots and backups; everything else works without it.

## Time zone

Baldur takes the zone from your browser on the first visit; change it in Settings → Schedule and notifications.
`Environment=BALDUR_TZ=Europe/Berlin` in `baldur.service` takes precedence (`system` – the system's zone).

## Jobs on your machines

- With root, an update is a systemd unit on the host Baldur connects to: `baldur-self` or `baldur-ct<ID>`.
  See `systemctl status baldur-ct101`, `journalctl -u baldur-ct101`.
- Log and exit code: `/var/log/baldur/<ID>.log` and `<ID>.rc` (last 20). Without root: a process detached from SSH, log in
  `~/.baldur/logi`.
- During a job the queue is in `/var/lib/baldur/zadanie.json`; after a restart Baldur picks it up again.

## Help

- Service log: `journalctl -u baldur`; job output: `/var/lib/baldur/logi`
- Lost phone and recovery codes (administrator account): `runuser -u baldur -- env HOME=/var/lib/baldur BALDUR_HOME=/var/lib/baldur baldur 2fa-off`
