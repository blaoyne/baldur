package core

import "testing"

// smartctl 7.5 podaje power_mode jako obiekt, starsze wcale; dysk SATA ma się czytać w obu wypadkach
func TestSmart75PowerMode(t *testing.T) {
	js := `{"device":{"name":"/dev/sda","type":"sat","protocol":"ATA"},"power_mode":{"ata_value":255,"name":"ACTIVE or IDLE"},"model_name":"TS240GMTS420S","serial_number":"X1","logical_block_size":512,"smart_status":{"passed":true},"power_on_time":{"hours":19452},"power_cycle_count":126,"temperature":{"current":53},"ata_smart_attributes":{"table":[{"id":5,"name":"Reallocated_Sector_Ct","value":100,"raw":{"value":0,"string":"0"}},{"id":169,"name":"Remaining_Lifetime_Perc","value":100,"raw":{"value":99,"string":"99"}},{"id":241,"name":"Host_Writes_32MiB","value":100,"raw":{"value":159158,"string":"159158"}}]}}`
	r, err := parseSmart([]string{"@d sda 468862128 0 TS240GMTS420S", "@j " + js, "@end"})
	if err != nil {
		t.Fatal(err)
	}
	d := r.Disks[0]
	if d.State != "ok" || d.Hours != 19452 || d.Temp != 53 || d.Wear != 1 || d.Written != 159158*32<<20 || d.Realloc != 0 {
		t.Fatalf("%+v", d)
	}
}

func TestSmartUsbAndWritten(t *testing.T) {
	js := func(raw string) string {
		return `{"model_name":"X","smart_status":{"passed":true},"power_on_time":{"hours":19104},"ata_smart_attributes":{"table":[{"id":241,"name":"Total_LBAs_Written","value":100,"raw":{"value":` + raw + `,"string":"` + raw + `"}}]}}`
	}
	r, err := parseSmart([]string{"@d sda 62500000 0 PSS", "@j " + js("4000"), "@d sdb 62500000 0 X", "@j " + js("9000000000"), "@d sdc 241660000 usb USB DISK 3.0", "@end"})
	if err != nil {
		t.Fatal(err)
	}
	if r.Disks[0].Written != 0 || r.Disks[1].Written != 9000000000*512 || r.Disks[2].Kind != "USB" || r.Disks[2].Model != "USB DISK 3.0" {
		t.Fatalf("%+v", r.Disks)
	}
}
