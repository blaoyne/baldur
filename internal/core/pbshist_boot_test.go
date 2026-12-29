package core

import "testing"

// restart PBS: ujemne liczniki i magazyn NFS zmierzony przed zamontowaniem
func TestPbsHistAfterReboot(t *testing.T) {
	r, err := parsePbsHist([]string{"@@node", `[{"time":1,"netin":500,"cpu":0.1},{"time":2,"netin":-171954,"cpu":0.15}]`,
		"@@store:nas", `[{"time":1,"used":3.26e12,"total":6e12},{"time":2,"used":3.26e12,"total":6e12},{"time":3,"used":3.27e12,"total":6e12},{"time":4,"used":2.19e12,"total":4.07e12}]`, "@@s3", "[]", "@@end"})
	if err != nil {
		t.Fatal(err)
	}
	n := r["rrd"].([]map[string]float64)
	if _, ok := n[1]["netin"]; ok || n[1]["cpu"] != 0.15 || n[0]["netin"] != 500 {
		t.Fatal(n)
	}
	s := r["stores"].(map[string]any)["nas"].([]map[string]float64)
	if _, ok := s[3]["used"]; ok || len(s) != 4 || s[2]["used"] != 3.27e12 {
		t.Fatal(s)
	}
}
