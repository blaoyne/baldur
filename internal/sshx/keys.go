package sshx

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"
)

// PublicKey – pierwszy istniejący klucz publiczny z ~/.ssh (ścieżka i treść).
func PublicKey() (string, string, error) {
	for _, n := range []string{"id_ed25519.pub", "id_ecdsa.pub", "id_rsa.pub"} {
		p := filepath.Join(SSHDir(), n)
		if b, err := os.ReadFile(p); err == nil {
			k := strings.TrimSpace(strings.TrimPrefix(string(b), "\uFEFF"))
			if _, _, _, _, err := ssh.ParseAuthorizedKey([]byte(k)); err != nil {
				return p, "", errors.New("dziwny plik klucza: " + p)
			}
			return p, k, nil
		}
	}
	return "", "", os.ErrNotExist
}

// GenerateKey – nowy klucz ed25519 bez hasła w ~/.ssh/id_ed25519 (nie nadpisuje istniejącego).
func GenerateKey(comment string) (string, string, error) {
	dir := SSHDir()
	priv := filepath.Join(dir, "id_ed25519")
	if _, err := os.Stat(priv); err == nil {
		return "", "", errors.New("~/.ssh/id_ed25519 już istnieje, ale nie ma pliku .pub")
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	pub, key, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return "", "", err
	}
	blk, err := ssh.MarshalPrivateKey(key, comment)
	if err != nil {
		return "", "", err
	}
	if err := os.WriteFile(priv, pem.EncodeToMemory(blk), 0o600); err != nil {
		return "", "", err
	}
	sp, _ := ssh.NewPublicKey(pub)
	line := strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sp))) + " " + comment
	if err := os.WriteFile(priv+".pub", []byte(line+"\n"), 0o644); err != nil {
		return "", "", err
	}
	return priv + ".pub", line, nil
}
