//go:build !windows

package sshx

import (
	"errors"
	"net"
	"os"
)

func dialAgent() (net.Conn, error) {
	s := os.Getenv("SSH_AUTH_SOCK")
	if s == "" {
		return nil, errors.New("brak agenta")
	}
	return net.Dial("unix", s)
}
