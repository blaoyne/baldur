package core

import (
	"context"
	"errors"
	"log"
	"regexp"
	"strings"
	"time"
)

var reDockName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,127}$`)

// dockCtlCmd – uruchamia, restartuje albo zatrzymuje jeden kontener i sprawdza, czy naprawdę tak się stało.
// Wstrzymany (paused) nie da się uruchomić zwykłym „start”, stąd unpause.
func dockCtlCmd(name, act string) string {
	return `PATH="$PATH:/usr/local/bin"; n=` + quote(name) + `; a=` + quote(act) + `
command -v docker >/dev/null 2>&1 || { echo "@err na tej maszynie nie ma Dockera"; exit 0; }
s=$(timeout 15 docker inspect --type container --format '{{.State.Status}}' "$n" 2>&1) || { echo "@err $(printf '%s' "$s" | tail -1)"; exit 0; }
if [ "$a" = rm ]; then
	case "$s" in running|paused|restarting) echo "@err kontener działa – najpierw go zatrzymaj"; exit 0 ;; esac
	e=$(timeout 90 docker rm "$n" 2>&1) && echo "@st gone" || echo "@err $(printf '%s' "$e" | tail -1)"
	exit 0
fi
[ "$a" = start ] && [ "$s" = paused ] && a=unpause
e=$(timeout 90 docker "$a" "$n" 2>&1) || { echo "@err $(printf '%s' "$e" | tail -1)"; exit 0; }
[ "$a" = stop ] || sleep 3
echo "@st $(timeout 15 docker inspect --type container --format '{{.State.Status}} {{.State.ExitCode}}' "$n" 2>/dev/null)"
[ "$a" = stop ] || timeout 10 docker logs --tail 1 "$n" 2>&1 | tail -1 | cut -c1-300 | sed 's/^/@log /'`
}

// DockCtl – „Uruchom”, „Restart”, „Zatrzymaj” i „Usuń” (tylko zatrzymany, bez wolumenów) przy kontenerze Dockera; zwraca świeżą listę
func (a *App) DockCtl(target, name, act string) (*Apps, error) {
	if !reDockName.MatchString(name) {
		return nil, errors.New("nieprawidłowa nazwa kontenera")
	}
	if act != "start" && act != "stop" && act != "restart" && act != "rm" {
		return nil, errors.New("nieznane działanie")
	}
	spec, _, _, err := a.termTarget(target)
	if err != nil {
		return nil, err
	}
	cmd := "sh -c " + quote(dockCtlCmd(name, act))
	if id, ok := strings.CutPrefix(target, "ct:"); ok {
		cmd = "pct exec " + id + " -- " + cmd + " </dev/null"
	}
	// zamknięta karta przeglądarki nie może uciąć polecenia w połowie
	ctx, cancel := context.WithTimeout(context.WithoutCancel(a.ctx), 150*time.Second)
	defer cancel()
	st, last, fail := "", "", ""
	if _, err := a.run.Run(ctx, spec, cmd, nil, func(l string) {
		if s, ok := strings.CutPrefix(l, "@st "); ok {
			st = strings.TrimSpace(s)
		} else if s, ok := strings.CutPrefix(l, "@log "); ok {
			last = strings.TrimSpace(s)
		} else if s, ok := strings.CutPrefix(l, "@err "); ok {
			fail = strings.TrimSpace(s)
		}
	}); err != nil {
		return nil, err
	}
	state, code, _ := strings.Cut(st, " ")
	switch {
	case fail != "":
		err = errors.New("Docker odmówił: " + fail)
	case st == "":
		err = errors.New("maszyna nie odpowiedziała")
	case act == "rm":
	case act != "stop" && state != "running":
		err = errors.New("kontener nie wstał (kod " + code + "): " + last)
	case act == "stop" && state == "running":
		err = errors.New("kontener dalej działa")
	}
	if err != nil {
		log.Printf("docker %s %s on %s: %v", act, name, target, err)
		return nil, err
	}
	log.Printf("docker %s %s on %s: ok", act, name, target)
	return a.Apps(target)
}
