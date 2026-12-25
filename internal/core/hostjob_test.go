package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func pveKey(a *App) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, m := range a.last {
		if m.Kind == "PVE" {
			return m.Key
		}
	}
	return ""
}

func itemLog(j *Job, key string) string {
	if q := j.item(key); q != nil {
		return strings.Join(q.Log, "\n")
	}
	return ""
}

// zerwane połączenie w trakcie aktualizacji: zadanie trwa na hoście, Baldur podpina się z powrotem
// i dostaje resztę przebiegu bez powtórek
func TestReconnectToHostJob(t *testing.T) {
	reconnectWait = 100 * time.Millisecond
	a, r := newTestApp(t)
	_ = a.Check()
	waitJob(t, a)
	key := pveKey(a)
	r.mu.Lock()
	r.slow, r.cut = "2", 12
	r.mu.Unlock()
	if err := a.Upgrade([]string{key}); err != nil {
		t.Fatal(err)
	}
	j := waitJob(t, a)
	log := itemLog(j, key)
	if !j.Ok || j.item(key).State != "ok" {
		t.Fatalf("%s\n%s\n%s", j.Result, strings.Join(j.Lines, "\n"), log)
	}
	if !r.cutDid || !strings.Contains(strings.Join(j.Lines, "\n"), "podpinam się ponownie") {
		t.Fatalf("połączenie nie zostało zerwane albo nie było ponownego podpięcia:\n%s", strings.Join(j.Lines, "\n"))
	}
	if strings.Count(log, "Unpacking openssl") != 1 || !strings.Contains(log, "Setting up openssl") {
		t.Fatalf("przebieg po podpięciu niepełny albo z powtórkami:\n%s", log)
	}
	if _, err := os.Stat(jobFile()); err == nil {
		t.Fatal("zapis kolejki został po zakończeniu")
	}
	// kod wyjścia i log zostają na hoście
	rc, _ := filepath.Glob(filepath.Join(r.home, "zadania", "*.rc"))
	if len(rc) != 1 {
		t.Fatalf("pliki .rc: %v", rc)
	}
	if b, _ := os.ReadFile(rc[0]); strings.TrimSpace(string(b)) != "0" {
		t.Fatalf("kod wyjścia: %q", b)
	}
}

// restart Baldura w trakcie: nowy proces wczytuje kolejkę, podpina się do zadania na hoście,
// pokazuje cały przebieg od początku i kończy resztę kolejki
func TestResumeAfterRestart(t *testing.T) {
	a, r := newTestApp(t)
	_ = a.Check()
	waitJob(t, a)
	var keys []string
	a.mu.Lock()
	for _, m := range a.last {
		if !m.Failed && m.Skipped == "" {
			keys = append(keys, m.Key)
		}
	}
	a.mu.Unlock()
	if len(keys) < 2 {
		t.Fatalf("za mało maszyn: %v", keys)
	}
	r.mu.Lock()
	r.slow = "2"
	r.mu.Unlock()
	if err := a.Upgrade(keys); err != nil {
		t.Fatal(err)
	}
	// poczekaj, aż host zgłosi ID zadania pierwszej maszyny, i „zabij” Baldura
	for i := 0; ; i++ {
		a.mu.Lock()
		ok := a.js != nil && a.js.Remote != ""
		a.mu.Unlock()
		if ok {
			break
		}
		if i > 200 {
			t.Fatal("host nie zgłosił zadania")
		}
		time.Sleep(25 * time.Millisecond)
	}
	a.cancel()
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(jobFile()); err != nil {
		t.Fatal("zamknięcie Baldura skasowało zapis kolejki")
	}
	// drugi start w czasie, gdy zadanie trwa, nie rusza (blokada na hoście)
	b := New(a.cfg, false, r, nil)
	defer func() { waitIdle(b); b.Close() }()
	if !b.ResumeJob() {
		t.Fatal("nie było czego wznawiać")
	}
	if err := b.Upgrade(keys); err != ErrBusy {
		t.Fatalf("drugie zadanie w trakcie wznowionego: %v", err)
	}
	j := waitJob(t, b)
	if !j.Ok || !strings.Contains(j.Result, "Zaktualizowano") {
		t.Fatalf("%s\n%s", j.Result, strings.Join(j.Lines, "\n"))
	}
	for _, k := range keys {
		q := j.item(k)
		if q == nil || q.State != "ok" {
			t.Fatalf("%s: %+v\n%s", k, q, strings.Join(j.Lines, "\n"))
		}
	}
	first := itemLog(j, j.Queue[0].Key)
	if strings.Count(first, "Unpacking openssl") != 1 || !strings.Contains(first, "apt-get update") {
		t.Fatalf("po wznowieniu nie widać całego przebiegu pierwszej maszyny:\n%s", first)
	}
	if !strings.Contains(strings.Join(j.Lines, "\n"), "podpinam się do zadania") {
		t.Fatalf("brak podpięcia:\n%s", strings.Join(j.Lines, "\n"))
	}
	if _, err := os.Stat(jobFile()); err == nil {
		t.Fatal("zapis kolejki został po zakończeniu")
	}
}

// drugie zadanie na tej samej maszynie (np. z drugiego Baldura) nie rusza, dopóki pierwsze trwa
func TestSecondJobRefused(t *testing.T) {
	a, r := newTestApp(t)
	_ = a.Check()
	waitJob(t, a)
	key := pveKey(a)
	r.mu.Lock()
	r.slow = "2"
	r.mu.Unlock()
	_ = a.Upgrade([]string{key})
	for i := 0; ; i++ {
		a.mu.Lock()
		ok := a.js != nil && a.js.Remote != ""
		a.mu.Unlock()
		if ok {
			break
		}
		if i > 200 {
			t.Fatal("host nie zgłosił zadania")
		}
		time.Sleep(25 * time.Millisecond)
	}
	// „drugi Baldur”: to samo polecenie prosto na host
	var out []string
	ms, _, _ := a.invokePkgs("root@pve", "PVE", "run upgrade self", "", Events{Info: func(k, v string) { out = append(out, k) }})
	if len(ms) != 1 || !ms[0].Failed || !strings.Contains(ms[0].Errors[0], "trwa już zadanie") {
		t.Fatalf("drugie zadanie nie zostało odrzucone: %+v", ms)
	}
	if j := waitJob(t, a); !j.Ok {
		t.Fatalf("pierwsze zadanie ucierpiało: %s", j.Result)
	}
}

// aktualizacja, która usunęłaby proxmox-ve: sprawdzenie pokazuje usuwane pakiety i błąd, a aktualizacja nie rusza
func TestMetaPackageGuard(t *testing.T) {
	a, r := newTestApp(t)
	if err := os.WriteFile(filepath.Join(r.home, "remv-meta"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_ = a.Check()
	j := waitJob(t, a)
	if j.Ok {
		t.Fatalf("sprawdzenie przeszło mimo usuwania proxmox-ve: %s", j.Result)
	}
	a.mu.Lock()
	var pve *Machine
	for _, m := range a.last {
		if m.Kind == "PVE" {
			pve = m
		}
	}
	a.mu.Unlock()
	if pve == nil || !pve.Failed || len(pve.Removes) != 2 || pve.Removes[1].Name != "proxmox-ve" || !strings.Contains(strings.Join(pve.Errors, " "), "usunęłaby proxmox-ve") {
		t.Fatalf("%+v", pve)
	}
	if err := a.Upgrade([]string{pve.Key}); err == nil {
		waitJob(t, a)
		t.Fatal("aktualizacja maszyny z błędem ruszyła")
	}
	if _, err := os.Stat(filepath.Join(r.home, "upgraded")); err == nil {
		t.Fatal("apt-get dist-upgrade został wykonany")
	}
}

// narzędzie: maszyny pominięte po sprawdzeniu na sucho są w kolejce i w wyniku, z powodem
func TestToolSkipped(t *testing.T) {
	a, _ := newTestApp(t)
	_ = a.Check()
	waitJob(t, a)
	var keys []string
	a.mu.Lock()
	for _, m := range a.last {
		if !m.Failed && m.Skipped == "" {
			keys = append(keys, m.Key)
		}
	}
	name := a.last[len(a.last)-1].Name
	a.mu.Unlock()
	last := keys[len(keys)-1]
	if err := a.ToolSkip("clean", keys[:len(keys)-1], map[string]string{last: "już jest ✓"}); err != nil {
		t.Fatal(err)
	}
	j := waitJob(t, a)
	q := j.item(last)
	if q == nil || q.State != "skip" || q.Note != "już jest ✓" || !strings.Contains(j.Result, "pominięte 1: "+q.Name+" (już jest)") {
		t.Fatalf("%s %+v (%s)", j.Result, q, name)
	}
	for _, k := range keys[:len(keys)-1] {
		if x := j.item(k); x.State != "ok" || !strings.HasPrefix(x.Note, "✓ gotowe") {
			t.Fatalf("po narzędziu zostaje tekst planu zamiast wyniku: %+v", x)
		}
	}
}
