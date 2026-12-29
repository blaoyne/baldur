package main

import (
	"fmt"
	"net"
	"time"

	"github.com/blaoyne/baldur/internal/core"
)

// demoSyslog – urządzenia w trybie pokazowym: prawdziwe pakiety wysyłane na port Baldura, gdy nasłuch jest włączony
func demoSyslog(app *core.App) {
	l := []string{
		`<14>%s gateway CEF:0|Ubiquiti|UniFi Network|9.3.33|401|WiFi Client Connected|1|UNIFIcategory=Monitoring UNIFIhost=gateway UNIFIclientAlias=laptop UNIFIwifiName=Home msg=laptop connected to Home on ap-hall.`,
		`<4>%s gateway [WAN_LOCAL-D-2147483647] DESCR="[WAN_LOCAL]Block All Traffic" IN=eth4 OUT= SRC=203.0.113.24 DST=198.51.100.7 LEN=40 PROTO=TCP SPT=51422 DPT=23`,
		`<30>%s gateway dnsmasq-dhcp[2211]: DHCPACK(br0) 192.168.50.71 02:00:00:aa:bb:cc printer`,
		`<29>%s ap-hall 020000aabbcc,U6-Lite-6.7.1+15000: hostapd[3120]: wifi1ap2: STA 02:00:00:11:22:33 IEEE 802.11: associated`,
		`<28>%s switch-rack 020000ddeeff,USW-24-7.1.26+15869: switch: TRAPMGR: Link Down: 0/14`,
		`<14>%s gateway CEF:0|Ubiquiti|UniFi Network|9.3.33|201|Threat Detected and Blocked|7|UNIFIcategory=Security UNIFIhost=gateway src=203.0.113.88 msg=A connection from 203.0.113.88 was blocked: port scan.`,
		`<27>%s nas smartd[812]: Device: /dev/sdb, 8 Currently unreadable (pending) sectors`,
	}
	for i := 0; ; i++ {
		if p := app.SyslogPort(); p > 0 {
			if c, err := net.Dial("udp", fmt.Sprintf("127.0.0.1:%d", p)); err == nil {
				fmt.Fprintf(c, l[(i*5)%len(l)], time.Now().Format(time.Stamp))
				c.Close()
			}
		}
		time.Sleep(1500 * time.Millisecond)
	}
}
