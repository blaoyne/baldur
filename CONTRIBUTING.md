# Contributing

Issues and pull requests are welcome in English or Polish. For a larger change, please open an issue first.

```
go run ./cmd/baldur -demo -dev 127.0.0.1:8080   # simulated servers
go vet ./... && go test ./...
sh scripts/build.sh                              # packages in dist/
```

| Directory | Contents |
|---|---|
| `cmd/baldur` | start-up, Windows window, API, demo |
| `internal/core` | checks, updates, jobs, bug report |
| `internal/remote` | `baldur.sh` – the part that runs on your machines |
| `internal/sshx`, `internal/pveapi` | SSH connections, Proxmox API |
| `internal/web` | sign-in, sessions, events |
| `ui` | interface embedded in the program |
| `ui/i18n` | translations |
| `deploy/lxc` | installer and service |

Code comments and source strings are in Polish. That is the language the project started in.

## Translations

One text per line in `ui/i18n/*.txt`: Polish ¦ English ¦ German ¦ Spanish. `{0}` is any text, `{#0}` a number.
A missing text stays in Polish. `go test ./ui/i18n` checks the files.

## Releases

Change `Version` in `internal/core/app.go` and both changelogs (group the entries under "New and changed" and "Fixes"), then push a tag such as `v4.0.1`. GitHub Actions builds the
packages and creates a draft release.
