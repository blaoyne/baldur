# Security

## Reporting a vulnerability

Please do not open a public issue. Use **Security → Report a vulnerability** in this repository; only the maintainer sees it.
Only the latest release receives fixes. This is a hobby project, so there is no guaranteed response time.

## What Baldur can do

Baldur holds an SSH key that gives it root on the Proxmox VE host, and through it on every container. Anyone who gets into
Baldur gets your servers. So:

- keep it on your home network or behind a VPN, never open to the Internet
- use HTTPS through a reverse proxy and turn on the app code (2FA) in Settings
- limit the key to the container's address with `from="…"` in `authorized_keys`
- give the Proxmox API token only the permissions listed under “How to create a token”

## What protects it

- password hashed with bcrypt, optional TOTP with recovery codes, lockout after wrong passwords
- read-only accounts get their own short list of commands and a separately built state without logs, keys and SSH addresses; anything not on the list is refused by the server. They still see machine names, installed package versions and the service addresses you listed, so give them only to people you trust
- opening a terminal asks for the password again (remembered for 15 minutes)
- a changed SSH server key means the connection is refused; an untrusted Proxmox certificate must be approved by fingerprint
- `-dev` has no sign-in and is meant only for `127.0.0.1`

## What leaves your network

Baldur has no telemetry. It connects out only for features you use:

- notifications: ntfy, Pushover or your Home Assistant
- new versions: `github.com`, only when you click “Check for a new version”; the package must match the SHA-256 in the release
- service addresses: the addresses you list in Settings, before and after updates and once a day
- speed tests: Ookla, Hetzner, Cloudflare
- Oh My Zsh: `github.com`, from the chosen machine
- ping in the Quayside layout: while it is on screen, the Proxmox host pings 1.1.1.1 (or 8.8.8.8 if that is silent) about every 10 seconds
- weather in the Quayside layout: your browser asks Open-Meteo, only after you allow location
