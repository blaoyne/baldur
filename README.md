<p align="center"><img src="ui/img/login.jpg" width="280" alt="Baldur"></p>

# Baldur

Updates and monitoring for a home Proxmox setup, on one page: the Proxmox VE host, Proxmox Backup Server, LXC containers
and other Debian or Ubuntu machines. Baldur connects over SSH and installs no agent on your machines.

[Polski](README.pl.md) · [Installation](docs/INSTALL.md) · [Changelog](CHANGELOG.md) · [Security](SECURITY.md)

![Dashboard](docs/img/dashboard.png)

| Quayside layout | Monitoring |
|---|---|
| ![Quayside layout](docs/img/quayside.png) | ![Monitoring](docs/img/monitoring.png) |

| Machine page with Docker containers | Host network: bridges, VLANs, machines |
|---|---|
| ![Machine page with Docker containers](docs/img/machine.png) | ![Host network: bridges, VLANs, machines](docs/img/network.png) |

| Backups with live output | Container recipes |
|---|---|
| ![Backups with live output](docs/img/backups.png) | ![Container recipes](docs/img/new-container.png) |

| Disk map | Update with live output |
|---|---|
| ![Disk map](docs/img/disk.png) | ![Update with live output](docs/img/update.png) |

<p align="center"><img src="docs/img/phone.png" width="760" alt="Baldur on a phone"></p>

## What it does

- **Updates:** check, dry run, snapshot before each container, live output, selected packages only, history
- **Safe runs:** on machines where Baldur has root, an update is a separate systemd job. It survives a dropped connection
  and a restart of Baldur, and it refuses to run if it would remove `proxmox-ve` or `proxmox-backup-server`
- **Services:** checks your addresses before and after updates, warns about expiring certificates
- **Monitoring:** live usage, history from the Proxmox API, snapshots, backups, container and host options
- **Tools:** cleanup, reclaiming disk space, apt repair, journal, Oh My Zsh, web terminal, disk map, speed tests, new container wizard
- **Restore:** a container from a backup, as a new one next to the original or in its place, with a safety backup first
- **Sign-in:** password, app code, or fingerprint and Face ID; separate read-only accounts
- **Service window:** unattended updates of selected containers and hosts, with a report
- **What runs where:** Docker containers and services of every machine, with ports and addresses; live logs, start, restart and stop containers
- **Syslog server:** entries from the router, switches and other devices (UniFi events included), live and searchable; UDP and TCP, off by default
- **Docker stacks:** edit docker-compose.yml and .env with a preview of the changes, a snapshot, a service check and a way back to the previous version; taking over Portainer stacks and containers without a compose file
- **Docker images:** finds newer images and, when you ask, updates compose services with a snapshot taken first
- **Disks and files:** S.M.A.R.T. health of physical machines, file upload by dropping on a machine
- **Notifications:** Home Assistant, ntfy, Pushover
- **Languages:** English, German, Spanish, Polish. Works on phones and tablets

Baldur does not update virtual machines through Proxmox. Add a Debian or Ubuntu VM as a separate SSH host instead.

## Try it without servers

You need Go 1.26 or newer:

```
go run ./cmd/baldur -demo -dev 127.0.0.1:8080
```

Then open <http://127.0.0.1:8080>. All machines are simulated.

## Install

- **Server** (LXC container with Debian): `baldur-server-*-linux-amd64.tar.gz` from Releases, see [docs/INSTALL.md](docs/INSTALL.md)
- **Windows:** `baldur-*-win64.zip` from Releases – the same interface in a window (needs WebView2, included in Windows 10/11).
  The file is not code-signed, so Windows may show a warning

## Security

Baldur has root access to your machines. Keep it on your home network or behind a VPN; do not expose it to the Internet.
Details and how to report a vulnerability: [SECURITY.md](SECURITY.md).

## Reporting bugs

About → **Report a bug…** prepares a report with names, addresses and passwords masked, and opens the form on GitHub.
Baldur sends nothing by itself. Issues are public, so read the report before you paste it.

## Contributing

See [CONTRIBUTING.md](CONTRIBUTING.md). Corrections to the German and Spanish translations are especially welcome.

## Licence

[MIT](LICENSE) © Ultima Tytus Łukaszewicz (Blåøyne). Bundled fonts and libraries: [THIRD-PARTY.md](THIRD-PARTY.md).
Baldur is an independent project, not affiliated with Proxmox Server Solutions GmbH.
