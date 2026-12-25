//go:build windows

package sshx

import (
	"net"
	"time"

	"github.com/Microsoft/go-winio"
)

// agent OpenSSH dla Windows (usługa ssh-agent)
func dialAgent() (net.Conn, error) {
	t := 300 * time.Millisecond
	return winio.DialPipe(`\\.\pipe\openssh-ssh-agent`, &t)
}
