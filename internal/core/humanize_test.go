package core

import "testing"

func TestHumanize(t *testing.T) {
	for in, want := range map[string]string{
		"@# ct101 media":               "▸ CT 101 media",
		"@@ Instalacja":                "  • Instalacja",
		"@= count 3":                   "    do aktualizacji: 3",
		"@p tzdata||2025b-4|Debian:13": "    pakiet tzdata  (nowy) → 2025b-4  (Debian:13)",
		"@end 0":                       "koniec ✓",
		"@ct 112 stopped tools":        "  CT 112 tools (stopped)",
	} {
		if got, _ := humanize(in); got != want {
			t.Errorf("%q → %q, oczekiwano %q", in, got, want)
		}
	}
	if _, ok := humanize("@done"); ok {
		t.Error("@done nie powinien trafiać do logu")
	}
}
